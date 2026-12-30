package testhelpers

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	endpoint "github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
	iam "github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
	"github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/credentials"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	iamsdk "github.com/yandex-cloud/go-sdk/v2/services/iam/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	replayConfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"google.golang.org/grpc"
)

type factoryTestKeys struct {
	iam.UnimplementedKeyServiceServer
}

func (factoryTestKeys) Get(_ context.Context, req *iam.GetKeyRequest) (*iam.Key, error) {
	return &iam.Key{Id: req.KeyId}, nil
}

func TestAcceptanceFactoriesReconfigureSeparateServers(t *testing.T) {
	setupProviderFactoryEnvironment(t)
	t.Setenv("YC_PLAINTEXT", "true")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	server := grpc.NewServer()
	endpoint.RegisterApiEndpointServiceServer(server, testDiscovery{address: address})
	iam.RegisterKeyServiceServer(server, factoryTestKeys{})
	go server.Serve(listener)
	t.Cleanup(server.Stop)

	t.Run("ordinary with user cleanup", func(t *testing.T) {
		suite := acceptance.New(t)
		first := newFactoryServer(t, suite)
		configurePublicProvider(t, first, address, "folder-one")
		firstConfig := ProviderConfig(t)
		firstSDK, err := suite.Config()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			// A user cleanup can still use the initial and latest clients
			// after Terraform has stopped its servers.
			requireFactoryKey(t, firstConfig.SDKv2)
			requireFactoryKey(t, firstSDK.SDK)
			requireFactoryKey(t, ProviderSDK(t)())
		})

		second := newFactoryServer(t, suite)
		if first == second {
			t.Fatal("factory reused a protocol server")
		}
		if _, err := second.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{}); err != nil {
			t.Fatal(err)
		}
		requireFactoryConfig(t, suite, "folder-one", firstConfig.SDKv2)
		configurePublicProvider(t, second, address, "folder-two")
		secondConfig := ProviderConfig(t)
		if secondConfig.SDKv2 == firstConfig.SDKv2 {
			t.Fatal("ordinary configurations reused a client")
		}
		requireFactoryConfig(t, suite, "folder-two", secondConfig.SDKv2)

		for i := 0; i < 2; i++ {
			invalid := newFactoryServer(t, suite)
			response := configurePublicProviderWithKey(t, invalid, address, "bad-folder", "{invalid-key}")
			var problems []string
			for _, diagnostic := range response.Diagnostics {
				if diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
					problems = append(problems, diagnostic.Summary+": "+diagnostic.Detail)
				}
			}
			if !strings.Contains(strings.Join(problems, "\n"), "invalid character") {
				t.Fatalf("ConfigureProvider attempt %d did not report the invalid key: %v", i+1, problems)
			}
			requireFactoryConfig(t, suite, "folder-two", secondConfig.SDKv2)
			stopFactoryServer(t, invalid)
		}
		recovered := newFactoryServer(t, suite)
		configurePublicProvider(t, recovered, address, "folder-three")
		latest := ProviderConfig(t)
		requireFactoryConfig(t, suite, "folder-three", latest.SDKv2)
		for _, rpc := range []tfprotov6.ProviderServer{first, second, recovered} {
			stopFactoryServer(t, rpc)
		}
		requireFactoryConfig(t, suite, "folder-three", latest.SDKv2)
	})

	t.Run("borrowed overlay SDK", func(t *testing.T) {
		client, err := sdk.Build(t.Context(),
			options.WithCredentials(&credentials.NoCredentials{}),
			options.WithEndpointsResolver(sdk.NewServiceEndpointsResolver(map[string]string{"iam": address})),
			options.WithPlaintext(),
		)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := client.Shutdown(context.Background()); err != nil {
				t.Error(err)
			}
		})
		t.Run("session after late installation", func(t *testing.T) {
			suite := acceptance.New(t)
			replayConfig.AcceptanceSDK = client
			t.Cleanup(func() { replayConfig.AcceptanceSDK = nil })
			for _, folder := range []string{"folder-one", "folder-two"} {
				rpc := newFactoryServer(t, suite)
				configurePublicProvider(t, rpc, address, folder)
				requireFactoryConfig(t, suite, folder, client)
				config, err := suite.Config()
				if err != nil || config.SDK != client {
					t.Fatalf("SDKv2 did not retain the overlay client: %v", err)
				}
				stopFactoryServer(t, rpc)
			}
		})
		requireFactoryKey(t, client)
	})
}

func newFactoryServer(t *testing.T, suite *acceptance.Session) tfprotov6.ProviderServer {
	t.Helper()
	server, err := suite.Protocol6Factories()["yandex"]()
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func stopFactoryServer(t *testing.T, server tfprotov6.ProviderServer) {
	t.Helper()
	response, err := server.StopProvider(t.Context(), &tfprotov6.StopProviderRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if response.Error != "" {
		t.Fatal(response.Error)
	}
}

func requireFactoryConfig(t *testing.T, suite *acceptance.Session, folder string, client *sdk.SDK) {
	t.Helper()
	framework := suite.FrameworkConfig()
	if got := framework.ProviderState.FolderID.ValueString(); got != folder || framework.SDKv2 != client {
		t.Fatalf("Framework folder = %q, same client = %t, want %q and the last configured client", got, framework.SDKv2 == client, folder)
	}
	pluginsdk, err := suite.Config()
	if err != nil {
		t.Fatal(err)
	}
	if pluginsdk.FolderID != folder {
		t.Fatalf("SDKv2 folder = %q, want %q", pluginsdk.FolderID, folder)
	}
}

func requireFactoryKey(t *testing.T, client *sdk.SDK) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	key, err := iamsdk.NewKeyClient(client).Get(ctx, &iam.GetKeyRequest{KeyId: "test-key"})
	if err != nil || key.GetId() != "test-key" {
		t.Fatalf("client cannot access loopback key after StopProvider: %v", err)
	}
}

package testhelpers

import (
	"context"
	"net"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	endpoint "github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
	"github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/credentials"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	replayConfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"google.golang.org/grpc"
)

type testDiscovery struct {
	endpoint.UnimplementedApiEndpointServiceServer
	address string
}

func (d testDiscovery) List(context.Context, *endpoint.ListApiEndpointsRequest) (*endpoint.ListApiEndpointsResponse, error) {
	return &endpoint.ListApiEndpointsResponse{
		Endpoints: []*endpoint.ApiEndpoint{{Id: "iam", Address: d.address}},
	}, nil
}

func TestAcceptanceFactoriesKeepConfiguredClientsPerTest(t *testing.T) {
	setupProviderFactoryEnvironment(t)

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	discovery := grpc.NewServer()
	endpoint.RegisterApiEndpointServiceServer(discovery, testDiscovery{address: listener.Addr().String()})
	go discovery.Serve(listener)
	t.Cleanup(discovery.Stop)

	var frameworkClients, sdkClients [2]*sdk.SDK
	t.Run("parallel", func(t *testing.T) {
		for i, folder := range []string{"test-folder-one", "test-folder-two"} {
			t.Run(folder, func(t *testing.T) {
				t.Parallel()
				factory := acceptance.ProtoV6ProviderFactories(t)["yandex"]
				first, err := factory()
				if err != nil {
					t.Fatal(err)
				}
				suite := acceptance.New(t)
				configuredSDK := acceptance.PluginSDKConfigFunc(t)
				if _, err := configuredSDK(); err == nil {
					t.Fatal("SDKv2 configuration was available before ConfigureProvider")
				}
				next, err := suite.Protocol6Factories()["yandex"]()
				if err != nil {
					t.Fatal(err)
				}
				if first == next {
					t.Fatal("factory reused a protocol server")
				}

				server := first
				if i == 1 {
					server = next
				}
				configurePublicProvider(t, server, listener.Addr().String(), folder)
				cfg := ProviderConfig(t)
				if got := cfg.ProviderState.FolderID.ValueString(); got != folder {
					t.Fatalf("Framework folder = %q, want %q", got, folder)
				}
				if suite.FrameworkConfig().SDKv2 != cfg.SDKv2 || ProviderSDK(t)() != cfg.SDKv2 {
					t.Fatal("suite and test helper use different configured Framework clients")
				}
				sdkConfig, err := suite.Config()
				if err != nil {
					t.Fatal(err)
				}
				if sdkConfig.FolderID != folder || sdkConfig.SDK == nil {
					t.Fatalf("SDKv2 provider did not retain the configuration for %q", folder)
				}

				fromCallback, err := configuredSDK()
				if err != nil || fromCallback != sdkConfig {
					t.Fatalf("configured SDKv2 state differs across entry points: %v", err)
				}
				legacy, err := acceptance.PluginSDKProviderFactories(t)["yandex"]()
				if err != nil || legacy != suite.Provider() || acceptance.PluginSDKProviders(t)["yandex"] != legacy {
					t.Fatalf("SDKv2 factories use a different provider: %v", err)
				}
				if got := acceptance.PluginSDKProvider(t); got != suite.Provider() {
					t.Fatal("SDK-only path did not reuse the suite provider")
				}
				stopped, err := server.StopProvider(context.Background(), &tfprotov6.StopProviderRequest{})
				if err != nil {
					t.Fatal(err)
				}
				if stopped.Error != "" {
					t.Fatal(stopped.Error)
				}
				if ProviderConfig(t).SDKv2 != cfg.SDKv2 {
					t.Fatal("configured client changed after StopProvider")
				}
				if retained, err := configuredSDK(); err != nil || retained != sdkConfig {
					t.Fatalf("SDKv2 configuration changed after StopProvider: %v", err)
				}
				frameworkClients[i], sdkClients[i] = cfg.SDKv2, sdkConfig.SDK
			})
		}
	})
	for name, clients := range map[string][2]*sdk.SDK{"Framework": frameworkClients, "SDKv2": sdkClients} {
		if clients[0] == nil || clients[1] == nil || clients[0] == clients[1] {
			t.Errorf("parallel tests do not have distinct %s clients", name)
		}
	}
}

func TestAcceptanceFactoriesReuseInstalledSDK(t *testing.T) {
	setupProviderFactoryEnvironment(t)

	client, err := sdk.Build(t.Context(),
		options.WithCredentials(&credentials.NoCredentials{}),
		options.WithEndpointsResolver(sdk.NewServiceEndpointsResolver(map[string]string{"iam": "127.0.0.1:1"})),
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

	t.Run("late installation", func(t *testing.T) {
		factory := acceptance.ProtoV6ProviderFactories(t)["yandex"]
		replayConfig.AcceptanceSDK = client
		t.Cleanup(func() { replayConfig.AcceptanceSDK = nil })

		published := PublishedProviderSDK(t)
		if published() != client {
			t.Fatal("Published-provider checks did not use the installed SDK")
		}

		server, err := factory()
		if err != nil {
			t.Fatal(err)
		}
		configurePublicProvider(t, server, "127.0.0.1:1", "test-folder-overlay")
		if ProviderConfig(t).SDKv2 != client {
			t.Fatal("Framework did not use the installed SDK")
		}
		suite := acceptance.New(t)
		if suite.FrameworkConfig().SDKv2 != client {
			t.Fatal("suite did not use the installed Framework SDK")
		}
		cfg, err := suite.Config()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.SDK != client {
			t.Fatal("SDKv2 did not use the installed SDK")
		}
		if published() != client {
			t.Fatal("post-upgrade checks did not use the configured SDK")
		}
	})
}

func setupProviderFactoryEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("YC_SERVICE_ACCOUNT_KEY_FILE", "")
}

func configurePublicProvider(t *testing.T, server tfprotov6.ProviderServer, address, folder string) {
	t.Helper()
	result := configurePublicProviderWithKey(t, server, address, folder, "")
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("ConfigureProvider: %s: %s", diagnostic.Summary, diagnostic.Detail)
		}
	}
}

func configurePublicProviderWithKey(t *testing.T, server tfprotov6.ProviderServer, address, folder, key string) *tfprotov6.ConfigureProviderResponse {
	t.Helper()
	schema, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range schema.Diagnostics {
		if diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("schema: %s: %s", diagnostic.Summary, diagnostic.Detail)
		}
	}
	objectType := schema.Provider.ValueType().(tftypes.Object)
	values := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
	for name, kind := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(kind, nil)
	}
	values["endpoint"] = tftypes.NewValue(tftypes.String, address)
	values["folder_id"] = tftypes.NewValue(tftypes.String, folder)
	values["plaintext"] = tftypes.NewValue(tftypes.Bool, true)
	if key == "" {
		values["token"] = tftypes.NewValue(tftypes.String, "t1.test.provider-factory")
	} else {
		values["service_account_key_file"] = tftypes.NewValue(tftypes.String, key)
	}
	raw, err := tfprotov6.NewDynamicValue(objectType, tftypes.NewValue(objectType, values))
	if err != nil {
		t.Fatal(err)
	}
	result, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{
		Config: &raw, TerraformVersion: "1.12.0",
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

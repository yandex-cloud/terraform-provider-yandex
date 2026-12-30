package acceptance

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/resourcemanager/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type folderGuardServer struct {
	resourcemanager.UnimplementedFolderServiceServer
	calls          atomic.Int32
	cloudsByFolder map[string]string
}

func (s *folderGuardServer) Get(_ context.Context, req *resourcemanager.GetFolderRequest) (*resourcemanager.Folder, error) {
	s.calls.Add(1)
	if req.GetFolderId() == "folder-unavailable" {
		return nil, status.Error(codes.NotFound, "fixture folder not found")
	}
	cloud := "cloud-original"
	if s.cloudsByFolder != nil {
		var ok bool
		cloud, ok = s.cloudsByFolder[req.GetFolderId()]
		if !ok {
			return nil, status.Error(codes.NotFound, "unexpected fixture folder")
		}
	}
	return &resourcemanager.Folder{Id: req.GetFolderId(), CloudId: cloud}, nil
}

type folderGuardDiscovery struct {
	endpoint.UnimplementedApiEndpointServiceServer
	address string
}

func (d folderGuardDiscovery) List(context.Context, *endpoint.ListApiEndpointsRequest) (*endpoint.ListApiEndpointsResponse, error) {
	return &endpoint.ListApiEndpointsResponse{Endpoints: []*endpoint.ApiEndpoint{
		{Id: "iam", Address: d.address},
		{Id: "resource-manager", Address: d.address},
	}}, nil
}

func TestCloudFolderGuard(t *testing.T) {
	const mismatch = "invalid cloud id: cloud-other != cloud-original"
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	server := grpc.NewServer()
	folders := &folderGuardServer{}
	endpoint.RegisterApiEndpointServiceServer(server, folderGuardDiscovery{address: address})
	resourcemanager.RegisterFolderServiceServer(server, folders)
	go server.Serve(listener)
	t.Cleanup(server.Stop)

	t.Setenv("TF_ACC", "1")
	t.Setenv("TF_ACCEPTANCE_REPLAY_MODE", "off")
	t.Setenv("TF_REPLAY_MODE", "")
	t.Setenv("TF_REPLAY_SA", "")
	t.Setenv("YC_FOLDER_ID", "folder-original")
	t.Setenv("YC_PLAINTEXT", "true")
	t.Setenv("YC_ENDPOINT", address)
	t.Setenv("YC_SERVICE_ACCOUNT_KEY_FILE", "")
	t.Setenv("YC_TOKEN", "t1.fixture.guard")

	t.Run("protocol 6 without PreCheck", func(t *testing.T) {
		t.Setenv("YC_CLOUD_ID", "cloud-original")
		factory := ProtoV6ProviderFactories(t)["yandex"]
		server, err := factory()
		if err != nil {
			t.Fatal(err)
		}
		raw := folderGuardConfig(t, server, address)
		if calls := folders.calls.Load(); calls != 0 {
			t.Fatalf("factory and schema made %d folder lookups, want 0", calls)
		}
		for range 2 {
			configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{
				Config: raw, TerraformVersion: "1.12.0",
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, diagnostic := range configured.Diagnostics {
				if diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
					t.Fatalf("ConfigureProvider: %s: %s", diagnostic.Summary, diagnostic.Detail)
				}
			}
		}
		if calls := folders.calls.Load(); calls != 1 {
			t.Fatalf("two configurations made %d folder lookups, want 1", calls)
		}
	})
	t.Run("protocol 6 mismatch without PreCheck", func(t *testing.T) {
		t.Setenv("YC_CLOUD_ID", "cloud-other")
		server, err := ProtoV6ProviderFactories(t)["yandex"]()
		if err != nil {
			t.Fatal(err)
		}
		raw := folderGuardConfig(t, server, address)
		configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{
			Config: raw, TerraformVersion: "1.12.0",
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, diagnostic := range configured.Diagnostics {
			if diagnostic.Severity == tfprotov6.DiagnosticSeverityError &&
				strings.Contains(diagnostic.Summary+": "+diagnostic.Detail, mismatch) {
				return
			}
		}
		t.Fatalf("ConfigureProvider accepted mismatched cloud and folder: %#v", configured.Diagnostics)
	})

	t.Run("PreCheck before configuring a server", func(t *testing.T) {
		t.Setenv("YC_CLOUD_ID", "cloud-other")
		before := folders.calls.Load()
		err := CheckCloudFolder(t.Context(), nil)
		if err == nil || !strings.Contains(err.Error(), mismatch) {
			t.Fatalf("CheckCloudFolder error = %v", err)
		}
		if calls := folders.calls.Load() - before; calls != 1 {
			t.Fatalf("PreCheck made %d folder lookups, want 1", calls)
		}
	})

	for _, test := range []struct {
		name      string
		mode      string
		variable  string
		value     string
		wantError string
		wantCalls int32
	}{
		{name: "legacy Providers mismatch", wantError: mismatch, wantCalls: 1},
		{name: "failed folder lookup", variable: "YC_FOLDER_ID", value: "folder-unavailable", wantCalls: 1},
		{name: "missing cloud ID", variable: "YC_CLOUD_ID"},
		{name: "missing folder ID", variable: "YC_FOLDER_ID"},
		{name: "unit", variable: "TF_ACC"},
		{name: "record", mode: "record"},
		{name: "replay", mode: "replay"},
		{name: "stock empty mode with TF_REPLAY_MODE", variable: "TF_REPLAY_MODE", value: "merge", wantError: mismatch, wantCalls: 1},
		{name: "stock empty mode with TF_REPLAY_SA", variable: "TF_REPLAY_SA", value: "fixture-transfer", wantError: mismatch, wantCalls: 1},
		{name: "stock off with TF_REPLAY_MODE", mode: "off", variable: "TF_REPLAY_MODE", value: "merge", wantError: mismatch, wantCalls: 1},
		{name: "stock off with TF_REPLAY_SA", mode: "off", variable: "TF_REPLAY_SA", value: "fixture-transfer", wantError: mismatch, wantCalls: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("YC_CLOUD_ID", "cloud-other")
			t.Setenv("TF_ACCEPTANCE_REPLAY_MODE", test.mode)
			if test.variable != "" {
				t.Setenv(test.variable, test.value)
			}
			before := folders.calls.Load()
			provider := PluginSDKProviders(t)["yandex"]
			if calls := folders.calls.Load() - before; calls != 0 {
				t.Fatalf("creating legacy Provider made %d folder lookups, want 0", calls)
			}
			config := terraform.NewResourceConfigRaw(map[string]interface{}{
				"endpoint": address, "plaintext": true,
			})
			diagnostics := provider.Configure(t.Context(), config)
			if diagnostics.HasError() != (test.wantError != "") {
				t.Fatalf("Configure diagnostics = %v, want error %q", diagnostics, test.wantError)
			}
			if test.wantError != "" && !strings.Contains(fmt.Sprint(diagnostics), test.wantError) {
				t.Fatalf("Configure diagnostics = %v, want error %q", diagnostics, test.wantError)
			}
			if calls := folders.calls.Load() - before; calls != test.wantCalls {
				t.Fatalf("Configure made %d folder lookups, want %d", calls, test.wantCalls)
			}
		})
	}
}

func folderGuardConfig(t *testing.T, server tfprotov6.ProviderServer, address string) *tfprotov6.DynamicValue {
	t.Helper()
	return acceptanceConfig(t, server, map[string]tftypes.Value{
		"endpoint":  tftypes.NewValue(tftypes.String, address),
		"plaintext": tftypes.NewValue(tftypes.Bool, true),
	})
}

func acceptanceConfig(t *testing.T, server tfprotov6.ProviderServer, overrides map[string]tftypes.Value) *tfprotov6.DynamicValue {
	t.Helper()
	response, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	object := response.Provider.ValueType().(tftypes.Object)
	values := make(map[string]tftypes.Value, len(object.AttributeTypes))
	for name, attribute := range object.AttributeTypes {
		values[name] = tftypes.NewValue(attribute, nil)
	}
	for name, value := range overrides {
		values[name] = value
	}
	raw, err := tfprotov6.NewDynamicValue(object, tftypes.NewValue(object, values))
	if err != nil {
		t.Fatal(err)
	}
	return &raw
}

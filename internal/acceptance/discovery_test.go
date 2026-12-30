package acceptance

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/resourcemanager/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/envlookup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	grpccredentials "google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

type discoveryFixture struct {
	folderGuardDiscovery
	lists          atomic.Int32
	rejectFirst    bool
	omitFirstIAM   bool
	cloudsByFolder map[string]string
}

func (s *discoveryFixture) List(ctx context.Context, req *endpoint.ListApiEndpointsRequest) (*endpoint.ListApiEndpointsResponse, error) {
	if s.lists.Add(1) == 1 {
		if s.rejectFirst {
			return nil, status.Error(codes.Unavailable, "temporary discovery failure")
		}
		if s.omitFirstIAM {
			return &endpoint.ListApiEndpointsResponse{Endpoints: []*endpoint.ApiEndpoint{
				{Id: "resource-manager", Address: s.address},
			}}, nil
		}
	}
	return s.folderGuardDiscovery.List(ctx, req)
}

func listenDiscovery(t *testing.T, useTLS bool, discovery *discoveryFixture) (*discoveryFixture, *folderGuardServer) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	var options []grpc.ServerOption
	if useTLS {
		cert := httptest.NewTLSServer(nil)
		certs := cert.TLS.Certificates
		cert.Close()
		options = append(options, grpc.Creds(grpccredentials.NewTLS(&tls.Config{Certificates: certs})))
	}
	server := grpc.NewServer(options...)
	discovery.address = listener.Addr().String()
	folders := &folderGuardServer{cloudsByFolder: discovery.cloudsByFolder}
	endpoint.RegisterApiEndpointServiceServer(server, discovery)
	resourcemanager.RegisterFolderServiceServer(server, folders)
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	return discovery, folders
}

func configureDiscoveryTest(t *testing.T, session *Session, overrides map[string]tftypes.Value) error {
	t.Helper()
	server, err := session.Protocol6Factories()["yandex"]()
	if err != nil {
		return err
	}
	configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{
		Config: acceptanceConfig(t, server, overrides), TerraformVersion: "1.12.0",
	})
	if err != nil {
		return err
	}
	for _, diag := range configured.Diagnostics {
		if diag.Severity == tfprotov6.DiagnosticSeverityError {
			return fmt.Errorf("%s: %s", diag.Summary, diag.Detail)
		}
	}
	return nil
}

func TestAcceptanceDiscovery(t *testing.T) {
	t.Setenv("TF_ACC", "1")
	t.Setenv("TF_ACCEPTANCE_REPLAY_MODE", "off")
	t.Setenv("YC_FOLDER_ID", "folder-original")
	t.Setenv("YC_CLOUD_ID", "cloud-original")
	t.Setenv("YC_SERVICE_ACCOUNT_KEY_FILE", "")
	t.Setenv("YC_TOKEN", "t1.fixture.discovery")
	t.Setenv("YC_INSECURE", "")
	t.Setenv("YC_PLAINTEXT", "")

	t.Run("explicit transport and folder sharing", func(t *testing.T) {
		discovery, folders := listenDiscovery(t, true, &discoveryFixture{})
		t.Setenv("YC_ENDPOINT", discovery.address)
		if got := CheckCloudFolder(t.Context(), nil); got == nil || !strings.Contains(got.Error(), "certificate") {
			t.Fatalf("default TLS check = %v, want certificate failure", got)
		}
		t.Setenv("YC_INSECURE", "true")
		if err := CheckCloudFolder(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		transport := envlookup.EnvironmentTransport()
		client, err := transport.NewEnvironmentSDK(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer client.Shutdown(t.Context())
		folder, err := transport.FolderByID(t.Context(), client, "cloud-original", "folder-original")
		if err != nil || folder.GetId() != "folder-original" {
			t.Fatalf("get folder after PreCheck = %v, %v", folder, err)
		}
		session := New(t)
		if err := configureDiscoveryTest(t, session, nil); err != nil {
			t.Fatal(err)
		}
		first := session.FrameworkConfig().SDKv2
		if err := configureDiscoveryTest(t, session, map[string]tftypes.Value{
			"folder_id": tftypes.NewValue(tftypes.String, "second-config-folder"),
		}); err != nil {
			t.Fatal(err)
		}
		config := session.FrameworkConfig()
		if first == nil || config.SDKv2 == nil || config.SDKv2 == first || config.ProviderState.FolderID.ValueString() != "second-config-folder" {
			t.Fatal("Framework configuration was not rebuilt with the new folder")
		}
		// SDKv2 only discovers endpoints when it needs to make an RPC.
		if lists, reads := discovery.lists.Load(), folders.calls.Load(); lists != 1 || reads != 1 {
			t.Fatalf("PreCheck, getter and two mux servers made %d List / %d Get, want 1 / 1", lists, reads)
		}
		t.Logf("PreCheck, getter and two mux servers: %d List / %d Get", discovery.lists.Load(), folders.calls.Load())

		t.Setenv("YC_FOLDER_ID", "folder-legacy")
		legacy := New(t)
		diagnostics := legacy.Provider().Configure(t.Context(), terraform.NewResourceConfigRaw(nil))
		if diagnostics.HasError() {
			t.Fatal(diagnostics)
		}
		sdkConfig, err := legacy.Config()
		if err != nil || !sdkConfig.Insecure || sdkConfig.Plaintext {
			t.Fatalf("legacy provider did not apply insecure TLS environment, error = %v", err)
		}
		if lists, reads := discovery.lists.Load(), folders.calls.Load(); lists != 1 || reads != 2 {
			t.Fatalf("legacy provider made total %d List / %d Get, want 1 / 2", lists, reads)
		}
		t.Setenv("YC_FOLDER_ID", "folder-original")

		// A TLS cache hit for an insecure connection must not bypass verification.
		t.Setenv("YC_INSECURE", "false")
		if got := CheckCloudFolder(t.Context(), nil); got == nil || !strings.Contains(got.Error(), "certificate") {
			t.Fatalf("TLS check after insecure success = %v, want certificate failure", got)
		}
		t.Setenv("YC_INSECURE", "true")
		if got := configureDiscoveryTest(t, New(t), map[string]tftypes.Value{
			"insecure": tftypes.NewValue(tftypes.Bool, false),
		}); got == nil || !strings.Contains(got.Error(), "certificate") {
			t.Fatalf("explicit insecure=false = %v, want certificate failure", got)
		}
		t.Setenv("YC_PLAINTEXT", "true")
		if got := CheckCloudFolder(t.Context(), nil); got == nil {
			t.Fatal("plaintext contacted a TLS-only endpoint")
		}
	})

	t.Run("parallel calls and retries", func(t *testing.T) {
		discovery, folders := listenDiscovery(t, false, &discoveryFixture{rejectFirst: true})
		t.Setenv("YC_ENDPOINT", discovery.address)
		t.Setenv("YC_PLAINTEXT", "true")
		if err := CheckCloudFolder(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "temporary discovery failure") {
			t.Fatalf("first discovery = %v, want transient error", err)
		}
		// Fill the cache through the same lookup used by the example getters.
		transport := envlookup.EnvironmentTransport()
		client, err := transport.NewEnvironmentSDK(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer client.Shutdown(t.Context())
		for range 2 {
			folder, err := transport.FolderByID(t.Context(), client, "cloud-other", "folder-original")
			if err == nil || folder != nil || !strings.Contains(err.Error(), "invalid cloud id") {
				t.Fatalf("mismatched folder = %v, %v", folder, err)
			}
			folder, err = transport.FolderByID(t.Context(), client, "cloud-original", "folder-unavailable")
			if err != nil || folder != nil {
				t.Fatalf("unavailable folder = %v, %v", folder, err)
			}
		}
		if _, err := transport.FolderByID(t.Context(), client, "cloud-original", "folder-original"); err != nil {
			t.Fatal(err)
		}
		t.Run("sessions", func(t *testing.T) {
			for i := range 3 {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					t.Parallel()
					session := New(t)
					id := fmt.Sprintf("session-folder-%d", i)
					if err := configureDiscoveryTest(t, session, map[string]tftypes.Value{
						"folder_id": tftypes.NewValue(tftypes.String, id),
					}); err != nil {
						t.Fatal(err)
					}
					if got := session.FrameworkConfig().ProviderState.FolderID.ValueString(); got != id {
						t.Fatalf("configured folder = %q, want %q", got, id)
					}
				})
			}
		})
		if lists, reads := discovery.lists.Load(), folders.calls.Load(); lists != 2 || reads != 5 {
			t.Fatalf("retry, getter and three sessions made %d List / %d Get, want 2 / 5", lists, reads)
		}
		t.Setenv("YC_FOLDER_ID", "new-folder")
		if err := CheckCloudFolder(t.Context(), nil); err != nil || folders.calls.Load() != 6 || discovery.lists.Load() != 2 {
			t.Fatalf("changed folder = %v, made %d List / %d Get, want 2 / 6", err, discovery.lists.Load(), folders.calls.Load())
		}
		t.Logf("retry, getter, three sessions and a changed folder: %d List / %d Get", discovery.lists.Load(), folders.calls.Load())
	})

	t.Run("environment and provider use separate endpoints", func(t *testing.T) {
		envAPI, envFolders := listenDiscovery(t, false, &discoveryFixture{
			cloudsByFolder: map[string]string{"env-folder": "env-cloud"},
		})
		hclAPI, hclFolders := listenDiscovery(t, false, &discoveryFixture{
			cloudsByFolder: map[string]string{"env-folder": "hcl-cloud", "hcl-folder": "hcl-cloud"},
		})
		t.Setenv("YC_ENDPOINT", envAPI.address)
		t.Setenv("YC_PLAINTEXT", "true")
		t.Setenv("YC_CLOUD_ID", "env-cloud")
		t.Setenv("YC_FOLDER_ID", "env-folder")

		values := map[string]tftypes.Value{
			"endpoint":  tftypes.NewValue(tftypes.String, hclAPI.address),
			"plaintext": tftypes.NewValue(tftypes.Bool, true),
			"cloud_id":  tftypes.NewValue(tftypes.String, "hcl-cloud"),
			"folder_id": tftypes.NewValue(tftypes.String, "hcl-folder"),
		}
		session := New(t)
		checkCalls := func(envGets int32) {
			t.Helper()
			if el, eg, hl, hg := envAPI.lists.Load(), envFolders.calls.Load(), hclAPI.lists.Load(), hclFolders.calls.Load(); el != 1 || eg != envGets || hl != 1 || hg != 0 {
				t.Fatalf("List/Get: env %d/%d, HCL %d/%d, want 1/%d and 1/0", el, eg, hl, hg, envGets)
			}
			t.Logf("List/Get: env 1/%d, HCL 1/0", envGets)
		}

		// Configure must protect the environment pair even without PreCheck.
		if err := configureDiscoveryTest(t, session, values); err != nil {
			t.Fatal(err)
		}
		state := session.FrameworkConfig().ProviderState
		if state.Endpoint.ValueString() != hclAPI.address || state.CloudID.ValueString() != "hcl-cloud" || state.FolderID.ValueString() != "hcl-folder" {
			t.Fatal("configured provider did not retain the HCL endpoint and pair")
		}
		checkCalls(1)
		if err := CheckCloudFolder(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		// This guard does not validate HCL pairs, including when both IDs differ.
		values["cloud_id"] = tftypes.NewValue(tftypes.String, "unverified-hcl-cloud")
		if err := configureDiscoveryTest(t, session, values); err != nil {
			t.Fatal(err)
		}
		checkCalls(1)

		t.Setenv("YC_CLOUD_ID", "wrong-env-cloud")
		for range 2 {
			err := configureDiscoveryTest(t, session, values)
			if err == nil || !strings.Contains(err.Error(), "invalid cloud id: wrong-env-cloud != env-cloud") {
				t.Fatalf("Configure without PreCheck and invalid environment pair = %v", err)
			}
		}
		checkCalls(3)

		t.Setenv("YC_FOLDER_ID", "")
		values["folder_id"] = tftypes.NewValue(tftypes.String, "")
		if err := configureDiscoveryTest(t, session, values); err != nil {
			t.Fatal(err)
		}
		if got := session.FrameworkConfig().ProviderState.FolderID.ValueString(); got != "" {
			t.Fatalf("provider folder = %q, want empty", got)
		}
		checkCalls(3)
	})

	t.Run("incomplete catalog is retried", func(t *testing.T) {
		discovery, _ := listenDiscovery(t, false, &discoveryFixture{omitFirstIAM: true})
		t.Setenv("YC_ENDPOINT", discovery.address)
		t.Setenv("YC_PLAINTEXT", "true")
		t.Setenv("YC_TOKEN", "fixture-oauth-token")
		transport := envlookup.EnvironmentTransport()
		if _, err := transport.NewEnvironmentSDK(t.Context()); err == nil || !strings.Contains(err.Error(), "IamTokenService.Create") {
			t.Fatalf("configuration with missing IAM endpoint = %v", err)
		}
		for range 2 {
			sdk, err := transport.NewEnvironmentSDK(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if err := sdk.Shutdown(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if got := discovery.lists.Load(); got != 2 {
			t.Fatalf("failed configure followed by two successful ones made %d List, want 2", got)
		}
		t.Logf("missing IAM then recovered catalog: %d List across three SDKs", discovery.lists.Load())
	})

	t.Run("cold concurrent discovery", func(t *testing.T) {
		discovery, folders := listenDiscovery(t, false, &discoveryFixture{})
		transport := envlookup.Transport{Endpoint: discovery.address, Plaintext: true}
		t.Run("simultaneous folder requests", func(t *testing.T) {
			for i := range 6 {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					t.Parallel()
					folder, err := transport.FolderByID(t.Context(), nil, "cloud-original", "folder-original")
					if err != nil || folder.GetId() != "folder-original" {
						t.Fatalf("folder = %v, %v", folder, err)
					}
				})
			}
		})
		if lists, reads := discovery.lists.Load(), folders.calls.Load(); lists != 1 || reads != 1 {
			t.Fatalf("parallel requests made %d List / %d Get, want 1 / 1", lists, reads)
		}
		t.Logf("six simultaneous requests on the new endpoint: %d List / %d Get", discovery.lists.Load(), folders.calls.Load())
	})
}

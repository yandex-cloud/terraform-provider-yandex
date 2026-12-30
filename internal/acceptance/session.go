package acceptance

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/envlookup"
	frameworkprovider "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	replayConfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/providermux"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex"
	frameworkconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig/framework"
)

// Session owns the test's SDKv2 provider and the clients of its protocol servers.
type Session struct {
	t           *testing.T
	sdkProvider func() (*schema.Provider, error)

	mu              sync.Mutex
	frameworkConfig frameworkconfig.Config
	ownedSDKs       map[*sdk.SDK]struct{}
}

var sessions sync.Map // *testing.T -> *Session

// New returns the session shared by the acceptance helpers for this test.
// Providers and clients are initialized only when requested.
func New(t *testing.T) *Session {
	if session, ok := sessions.Load(t); ok {
		return session.(*Session)
	}
	candidate := newSession(t)
	session, loaded := sessions.LoadOrStore(t, candidate)
	if !loaded {
		t.Cleanup(func() {
			defer sessions.Delete(t)
			candidate.closeClients()
		})
	}
	return session.(*Session)
}

func newSession(t *testing.T) *Session {
	session := &Session{t: t, ownedSDKs: make(map[*sdk.SDK]struct{})}
	session.sdkProvider = sync.OnceValues(func() (*schema.Provider, error) {
		provider, err := yandex.NewPluginSDKProviderWithOptions(yandex.ProviderOptions{ConfigurationContext: context.Background()})
		if err != nil {
			return nil, fmt.Errorf("register acceptance provider: %w", err)
		}
		for _, field := range []struct{ name, env string }{
			{"insecure", "YC_INSECURE"},
			{"plaintext", "YC_PLAINTEXT"},
		} {
			provider.Schema[field.name].DefaultFunc = func() (interface{}, error) {
				if !ordinaryMode() {
					return false, nil
				}
				value, _ := strconv.ParseBool(os.Getenv(field.env))
				return value, nil
			}
		}
		configure := provider.ConfigureContextFunc
		provider.ConfigureContextFunc = func(ctx context.Context, data *schema.ResourceData) (interface{}, diag.Diagnostics) {
			meta, diagnostics := configure(ctx, data)
			if diagnostics.HasError() {
				return meta, diagnostics
			}
			config := meta.(*yandex.Config)
			session.trackSDK(config.SDK)
			if err := CheckCloudFolder(ctx, nil); err != nil {
				return nil, append(diagnostics, diag.FromErr(err)...)
			}
			return config, diagnostics
		}
		return provider, nil
	})
	return session
}

// ProtoV6ProviderFactories returns the provider factory for this test's session.
func ProtoV6ProviderFactories(t *testing.T) map[string]func() (tfprotov6.ProviderServer, error) {
	return New(t).Protocol6Factories()
}

// PluginSDKProvider returns the SDKv2 provider of the same session.
func PluginSDKProvider(t *testing.T) *schema.Provider {
	return New(t).Provider()
}

// PluginSDKProviders preserves the SDKv2 provider map used by legacy TestCases.
func PluginSDKProviders(t *testing.T) map[string]*schema.Provider {
	return New(t).Providers()
}

// PluginSDKProviderFactories returns a lazily created SDKv2 provider.
func PluginSDKProviderFactories(t *testing.T) map[string]func() (*schema.Provider, error) {
	return New(t).ProviderFactories()
}

// PluginSDKConfig returns the SDKv2 configuration after ConfigureProvider.
func PluginSDKConfig(t *testing.T) (*yandex.Config, error) {
	return New(t).Config()
}

// PluginSDKConfigFunc supplies the SDKv2 configuration when a check runs,
// after Terraform has configured this test's provider.
func PluginSDKConfigFunc(t *testing.T) func() (*yandex.Config, error) {
	return New(t).Config
}

func (s *Session) Provider() *schema.Provider {
	s.t.Helper()
	provider, err := s.sdkProvider()
	if err != nil {
		s.t.Fatal(err)
	}
	return provider
}

func (s *Session) Providers() map[string]*schema.Provider {
	return map[string]*schema.Provider{"yandex": s.Provider()}
}

// Protocol6Factories gives each invocation a fresh server over this session.
func (s *Session) Protocol6Factories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){"yandex": func() (tfprotov6.ProviderServer, error) {
		sdkProvider, err := s.sdkProvider()
		if err != nil {
			return nil, err
		}
		var discover replayConfig.DiscoverEndpoints
		if ordinaryMode() {
			discover = envlookup.DiscoverEndpoints
		}
		framework := frameworkprovider.NewFrameworkProviderWithDiscovery(discover)
		factory, err := providermux.New(context.Background(), sdkProvider, framework)
		if err != nil {
			return nil, err
		}
		return &sessionServer{ProviderServer: factory(), session: s, framework: framework}, nil
	}}
}

type sessionServer struct {
	tfprotov6.ProviderServer
	session   *Session
	framework *frameworkprovider.Provider
}

func (s *sessionServer) ConfigureProvider(ctx context.Context, req *tfprotov6.ConfigureProviderRequest) (*tfprotov6.ConfigureProviderResponse, error) {
	response, err := s.ProviderServer.ConfigureProvider(ctx, req)
	config := s.framework.GetConfig()
	s.session.trackSDK(config.SDKv2)
	if err != nil || response == nil || config.SDKv2 == nil {
		return response, err
	}
	for _, diagnostic := range response.Diagnostics {
		if diagnostic != nil && diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
			return response, nil
		}
	}

	// A schema-only Configure must not publish the state of an older server.
	if req.Config == nil {
		return response, nil
	}
	isNull, configErr := req.Config.IsNull()
	if configErr == nil && !isNull {
		s.session.mu.Lock()
		s.session.frameworkConfig = config
		s.session.mu.Unlock()
	}
	return response, nil
}

// FrameworkConfig returns the last successfully configured client, including
// after StopProvider and until the test's application cleanup has run.
func (s *Session) FrameworkConfig() frameworkconfig.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frameworkConfig
}

func (s *Session) trackSDK(client *sdk.SDK) {
	if client == nil || client == replayConfig.AcceptanceSDK {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ownedSDKs != nil {
		s.ownedSDKs[client] = struct{}{}
	}
}

func (s *Session) closeClients() {
	s.mu.Lock()
	clients := s.ownedSDKs
	s.ownedSDKs = nil
	s.mu.Unlock()
	for client := range clients {
		shutdownOwnedSDK(s.t, client, nil)
	}
}

func (s *Session) Config() (*yandex.Config, error) {
	provider, err := s.sdkProvider()
	if err != nil {
		return nil, err
	}
	return sdkConfig(provider)
}

func sdkConfig(provider *schema.Provider) (*yandex.Config, error) {
	meta := provider.Meta()
	if meta == nil {
		return nil, fmt.Errorf("acceptance provider is not configured")
	}
	config, ok := meta.(*yandex.Config)
	if !ok {
		return nil, fmt.Errorf("acceptance provider configuration: expected non-nil *yandex.Config, got %T", meta)
	}
	if config == nil {
		return nil, fmt.Errorf("acceptance provider configuration is a nil *yandex.Config")
	}
	return config, nil
}

func shutdownOwnedSDK(t *testing.T, client, overlaySDK *sdk.SDK) {
	t.Helper()
	// The Replay overlay owns and cleans up its SDK.
	if client == nil || client == overlaySDK || client == replayConfig.AcceptanceSDK {
		return
	}
	if err := client.Shutdown(context.Background()); err != nil {
		t.Error(err)
	}
}

var testAccEnvVars = []string{
	"YC_FOLDER_ID",
	"YC_ZONE",
	"YC_LOGIN",
	"YC_LOGIN_2",
	"YC_STORAGE_ENDPOINT_URL",
	"YC_MESSAGE_QUEUE_ENDPOINT",
}

var testAccForAuthEnvVars = []string{
	"YC_TOKEN",
	"YC_SERVICE_ACCOUNT_KEY_FILE",
}

func PreCheck(t *testing.T) {
	for _, varName := range testAccEnvVars {
		if val := os.Getenv(varName); val == "" {
			t.Fatalf("%s must be set for acceptance tests", varName)
		}
	}

	for _, varName := range testAccForAuthEnvVars {
		if val := os.Getenv(varName); val != "" {
			if err := CheckCloudFolder(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("one of the variables: %s must be set for acceptance tests", strings.Join(testAccForAuthEnvVars, ", "))
}

func (s *Session) ProviderFactories() map[string]func() (*schema.Provider, error) {
	return map[string]func() (*schema.Provider, error){"yandex": s.sdkProvider}
}

func FolderID() string {
	return os.Getenv("YC_FOLDER_ID")
}

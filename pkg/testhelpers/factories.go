package testhelpers

import (
	"testing"

	"github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	configuration "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig/framework"
)

// ProviderConfig returns the Framework configuration Terraform applied to
// this test's provider, for use in checks called after ConfigureProvider.
func ProviderConfig(t *testing.T) configuration.Config {
	t.Helper()
	cfg := acceptance.New(t).FrameworkConfig()
	if cfg.SDKv2 == nil {
		t.Fatal("acceptance Framework provider was not configured for this test")
	}
	return cfg
}

// ProviderSDK defers access to the configured client until a TestCheckFunc
// runs, after Terraform has configured this test's server.
func ProviderSDK(t *testing.T) func() *sdk.SDK {
	return func() *sdk.SDK { return ProviderConfig(t).SDKv2 }
}

// PublishedProviderSDK supplies the check client for a step using a released provider.
func PublishedProviderSDK(t *testing.T) func() *sdk.SDK {
	return acceptance.PublishedProviderSDK(t)
}

package providerconfig_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	terraform2 "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func TestProviderSharedCredentialsFileAndProfile(t *testing.T) {
	testProvider, err := yandex.NewPluginSDKProvider()
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}

	raw := map[string]interface{}{
		"token":                   "any_string_like_a_oauth",
		"shared_credentials_file": "testdata/shared-credentials-file",
		"profile":                 "prod-profile",
	}

	diags := testProvider.Configure(context.Background(), terraform2.NewResourceConfigRaw(raw))
	if diags != nil && diags.HasError() {
		for _, d := range diags {
			if d.Severity == diag.Error {
				t.Fatalf("error configuring provider: %s", d.Summary)
			}
		}
	}

	if err := testProvider.InternalValidate(); err != nil {
		t.Fatalf("err: %s", err)
	}

	conf := testProvider.Meta().(*providerconfig.Config)
	assert.Equal(t, "testdata/shared-credentials-file", conf.SharedCredentialsFile)
	assert.Equal(t, "prod-profile", conf.Profile)
}

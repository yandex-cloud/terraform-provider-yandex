package acceptance

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	replayConfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
)

// PublishedProviderSDK supplies a private check client while a step uses a
// released provider with environment-only settings. After the upgrade, checks
// use the in-process provider's configured client.
func PublishedProviderSDK(t *testing.T) func() *sdk.SDK {
	published := sync.OnceValues(func() (*sdk.SDK, error) {
		ctx := t.Context()
		instance := framework.NewFrameworkProvider().(*framework.Provider)
		var schema provider.SchemaResponse
		instance.Schema(ctx, provider.SchemaRequest{}, &schema)
		if schema.Diagnostics.HasError() {
			return nil, fmt.Errorf("read published provider schema: %v", schema.Diagnostics)
		}

		object := schema.Schema.Type().TerraformType(ctx).(tftypes.Object)
		values := make(map[string]tftypes.Value, len(object.AttributeTypes))
		for name, kind := range object.AttributeTypes {
			values[name] = tftypes.NewValue(kind, nil)
		}
		var configured provider.ConfigureResponse
		instance.Configure(ctx, provider.ConfigureRequest{
			Config: tfsdk.Config{Schema: schema.Schema, Raw: tftypes.NewValue(object, values)},
		}, &configured)
		client := instance.GetConfig().SDKv2
		if client != nil {
			overlaySDK := replayConfig.AcceptanceSDK
			t.Cleanup(func() { shutdownOwnedSDK(t, client, overlaySDK) })
		}
		if configured.Diagnostics.HasError() {
			return nil, fmt.Errorf("configure published provider: %v", configured.Diagnostics)
		}
		if client == nil {
			return nil, errors.New("check client for the published provider was not configured")
		}
		return client, nil
	})
	return func() *sdk.SDK {
		t.Helper()
		if client := New(t).FrameworkConfig().SDKv2; client != nil {
			return client
		}
		client, err := published()
		if err != nil {
			t.Fatal(err)
		}
		return client
	}
}

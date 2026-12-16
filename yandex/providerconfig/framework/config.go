// Package framework composes the public provider's service configuration.
package framework

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-sdk/v2/credentials"
	core "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	configutil "github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
	datalens "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/datalens/providerconfig"
	messagequeue "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/message_queue/providerconfig"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/framework/s3"
	storage "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/providerconfig"
	yq "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/providerconfig"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/yqsdk"
)

// State is decoded in one operation so the native Terraform values and diagnostics are preserved.
type State struct {
	core.State
	storage.StorageState
	messagequeue.MessageQueueState
	datalens.DataLensState
	yq.YQState
}

func Attributes(base map[string]schema.Attribute, descriptions map[string]string) (map[string]schema.Attribute, error) {
	return configutil.MergeProviderAttributes(base,
		storage.FrameworkAttributes(descriptions), messagequeue.FrameworkAttributes(descriptions),
		datalens.FrameworkAttributes(descriptions), yq.FrameworkAttributes(descriptions),
	)
}

func (s *State) ApplyDefaults() {
	s.StorageState.ApplyDefaults()
	s.MessageQueueState.ApplyDefaults()
	s.DataLensState.ApplyDefaults()
	s.YQState.ApplyDefaults()
}

// Config preserves the typed configuration returned by the public sweeper helper.
// The embedded core owns shared clients; ProviderState owns all decoded settings.
type Config struct {
	core.Config
	ProviderState State
	storage.StorageConfig
	yq.YQConfig
}

var _ yq.SDKProvider = (*Config)(nil)

// CoreConfig applies the current public fields before passing configuration to a resource.
func (c *Config) CoreConfig() *core.Config {
	c.Config.ProviderState = c.ProviderState.State
	c.Config.ServiceData = c
	return &c.Config
}

func (c *Config) Credentials(ctx context.Context) (credentials.Credentials, error) {
	return core.Credentials(ctx, c.ProviderState.State)
}

func (c *Config) InitAndValidate(ctx context.Context, terraformVersion string, sweeper bool, diags diag.Diagnostics) diag.Diagnostics {
	coreConfig := c.CoreConfig()
	if core.AcceptanceSDK != nil {
		coreConfig.UserAgent = types.StringValue(configutil.BuildUserAgent(terraformVersion, sweeper))
		coreConfig.SDKv2 = core.AcceptanceSDK
		return diags
	}
	diags = coreConfig.InitAndValidate(ctx, terraformVersion, sweeper, diags)
	if diags.HasError() {
		return diags
	}
	err := c.YQConfig.Initialize(ctx, c.ProviderState.YQState, c.ProviderState.FolderID.ValueString(), c.ProviderState.Insecure.ValueBool(), c.ProviderState.Plaintext.ValueBool(), c.GetIAMToken)
	if err != nil {
		diags.AddError("Failed to configure", err.Error())
		return diags
	}
	if err = c.StorageConfig.Initialize(ctx, c.ProviderState.StorageState, c.GetIAMToken); err != nil {
		diags.AddError("Failed to configure", err.Error())
	}
	return diags
}

func (c *Config) GetS3Client(ctx context.Context, accessKey, secretKey string) (*s3.Client, error) {
	return c.StorageConfig.GetS3Client(ctx, accessKey, secretKey, c.ProviderState.StorageEndpoint.ValueString())
}

// SweeperConfig composes service settings without applying provider defaults.
func SweeperConfig(state core.State) *Config {
	c := &Config{}
	c.ProviderState = State{
		State:         state,
		StorageState:  storage.SweeperState(),
		DataLensState: datalens.SweeperState(),
		YQState:       yq.SweeperState(),
	}
	c.CoreConfig()
	return c
}

// YQSDK exposes the initialized Query client to Query resources.
func (c *Config) YQSDK() *yqsdk.SDK { return c.YqSdk }

// DataLensProviderState exposes DataLens settings to DataLens resources.
func (c *Config) DataLensProviderState() datalens.DataLensState { return c.ProviderState.DataLensState }

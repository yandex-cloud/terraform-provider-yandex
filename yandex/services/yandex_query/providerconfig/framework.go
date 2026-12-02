package providerconfig

import (
	"context"
	"crypto/tls"

	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	frameworkconfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/yqsdk"
)

type YQState struct {
	YQEndpoint types.String `tfsdk:"yq_endpoint"`
}

func FrameworkAttributes(descriptions map[string]string) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"yq_endpoint": schema.StringAttribute{Optional: true, Description: descriptions["yq_endpoint"]},
	}
}

func (s *YQState) ApplyDefaults() {
	s.YQEndpoint = types.StringValue(config.StringOrEnv(s.YQEndpoint.ValueString(), "YC_YQ_ENDPOINT", DefaultEndpoint))
}

type YQConfig struct {
	YqSdk *yqsdk.SDK
}

func (c *YQConfig) Initialize(ctx context.Context, state YQState, folderID string, insecure, plaintext bool, token func(context.Context) (string, error)) (err error) {
	c.YqSdk, err = yqsdk.NewYQSDK(ctx, yqsdk.Config{
		AuthTokenProvider: token,
		FolderID:          folderID,
		TLSConfig:         &tls.Config{InsecureSkipVerify: insecure},
		Endpoint:          state.YQEndpoint.ValueString(),
		Plaintext:         plaintext,
	})
	return err
}

func SweeperState() YQState {
	return YQState{YQEndpoint: types.StringValue(DefaultEndpoint)}
}

// SDKProvider supplies the Query SDK to Framework resources.
type SDKProvider interface {
	YQSDK() *yqsdk.SDK
}

// FrameworkSDK reads the service capability supplied by provider assembly.
func FrameworkSDK(c *frameworkconfig.Config) *yqsdk.SDK {
	if service, ok := c.ServiceData.(SDKProvider); ok {
		return service.YQSDK()
	}
	return nil
}

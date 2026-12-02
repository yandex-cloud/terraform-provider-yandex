package providerconfig

import (
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	frameworkconfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
)

type DataLensState struct {
	DatalensEndpoint types.String `tfsdk:"datalens_endpoint"`
}

func FrameworkAttributes(descriptions map[string]string) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"datalens_endpoint": schema.StringAttribute{Optional: true, Description: descriptions["datalens_endpoint"]},
	}
}

func (s *DataLensState) ApplyDefaults() {
	s.DatalensEndpoint = types.StringValue(config.StringOrEnv(s.DatalensEndpoint.ValueString(), "YC_DATALENS_ENDPOINT", DefaultEndpoint))
}

func SweeperState() DataLensState {
	return DataLensState{DatalensEndpoint: types.StringValue(config.StringOrEnv("", "YC_DATALENS_ENDPOINT", DefaultEndpoint))}
}

// FrameworkState reads the service capability supplied by provider assembly.
func FrameworkState(c *frameworkconfig.Config) DataLensState {
	if service, ok := c.ServiceData.(interface{ DataLensProviderState() DataLensState }); ok {
		return service.DataLensProviderState()
	}
	return DataLensState{}
}

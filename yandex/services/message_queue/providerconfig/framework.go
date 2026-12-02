package providerconfig

import (
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
)

type MessageQueueState struct {
	YMQEndpoint  types.String `tfsdk:"ymq_endpoint"`
	YMQAccessKey types.String `tfsdk:"ymq_access_key"`
	YMQSecretKey types.String `tfsdk:"ymq_secret_key"`
}

func FrameworkAttributes(descriptions map[string]string) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"ymq_endpoint":   schema.StringAttribute{Optional: true, Description: descriptions["ymq_endpoint"]},
		"ymq_access_key": schema.StringAttribute{Optional: true, Description: descriptions["ymq_access_key"]},
		"ymq_secret_key": schema.StringAttribute{Optional: true, Sensitive: true, Description: descriptions["ymq_secret_key"]},
	}
}

func (s *MessageQueueState) ApplyDefaults() {
	s.YMQEndpoint = types.StringValue(config.StringOrEnv(s.YMQEndpoint.ValueString(), "YC_MESSAGE_QUEUE_ENDPOINT", DefaultEndpoint))
	s.YMQAccessKey = types.StringValue(config.StringOrEnv(s.YMQAccessKey.ValueString(), "YC_MESSAGE_QUEUE_ACCESS_KEY", ""))
	s.YMQSecretKey = types.StringValue(config.StringOrEnv(s.YMQSecretKey.ValueString(), "YC_MESSAGE_QUEUE_SECRET_KEY", ""))
}

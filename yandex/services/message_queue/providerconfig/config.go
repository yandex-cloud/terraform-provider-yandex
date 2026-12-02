package providerconfig

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	configutil "github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
)

// MessageQueueSDKConfig provides defaults for queues without explicit credentials.
type MessageQueueSDKConfig struct {
	YMQEndpoint  string
	YMQAccessKey string
	YMQSecretKey string
}

func ReadSDKConfig(d *schema.ResourceData) MessageQueueSDKConfig {
	return MessageQueueSDKConfig{
		YMQEndpoint:  configutil.StringOrEnv(d.Get("ymq_endpoint").(string), "YC_MESSAGE_QUEUE_ENDPOINT", DefaultEndpoint),
		YMQAccessKey: configutil.StringOrEnv(d.Get("ymq_access_key").(string), "YC_MESSAGE_QUEUE_ACCESS_KEY", ""),
		YMQSecretKey: configutil.StringOrEnv(d.Get("ymq_secret_key").(string), "YC_MESSAGE_QUEUE_SECRET_KEY", ""),
	}
}

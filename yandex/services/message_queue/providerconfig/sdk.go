package providerconfig

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func SDKSchema(descriptions map[string]string) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"ymq_endpoint": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: descriptions["ymq_endpoint"],
		},
		"ymq_access_key": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: descriptions["ymq_access_key"],
		},
		"ymq_secret_key": {
			Type:        schema.TypeString,
			Optional:    true,
			Sensitive:   true,
			Description: descriptions["ymq_secret_key"],
		},
	}
}

package providerconfig

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func SDKSchema(descriptions map[string]string) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"storage_endpoint": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: descriptions["storage_endpoint"],
		},
		"storage_access_key": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: descriptions["storage_access_key"],
		},
		"storage_secret_key": {
			Type:        schema.TypeString,
			Optional:    true,
			Sensitive:   true,
			Description: descriptions["storage_secret_key"],
		},
		"shared_credentials_file": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: descriptions["shared_credentials_file"],
		},
		"profile": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: descriptions["profile"],
		},
	}
}

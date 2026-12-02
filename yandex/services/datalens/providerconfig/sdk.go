package providerconfig

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func SDKSchema(descriptions map[string]string) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"datalens_endpoint": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: descriptions["datalens_endpoint"],
		},
	}
}

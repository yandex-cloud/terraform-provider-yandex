package defaultschema

import (
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
)

func ServiceAccountId() *schema.StringAttribute {
	return &schema.StringAttribute{
		MarkdownDescription: common.ResourceDescriptions["service_account_id"],
		Required:            true,
	}
}

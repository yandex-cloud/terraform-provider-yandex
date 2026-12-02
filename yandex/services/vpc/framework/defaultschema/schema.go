package defaultschema

import (
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
)

func SecurityGroupIds() *schema.SetAttribute {
	return &schema.SetAttribute{
		MarkdownDescription: common.ResourceDescriptions["security_group_ids"],
		Optional:            true,
		ElementType:         types.StringType,
	}
}

func SubnetIds() *schema.SetAttribute {
	return &schema.SetAttribute{
		MarkdownDescription: common.ResourceDescriptions["subnet_ids"],
		Required:            true,
		ElementType:         types.StringType,
		PlanModifiers: []planmodifier.Set{
			setplanmodifier.RequiresReplace(),
		},
	}
}

func NetworkId(modifiers ...planmodifier.String) *schema.StringAttribute {
	return &schema.StringAttribute{
		MarkdownDescription: common.ResourceDescriptions["network_id"],
		Required:            true,
		PlanModifiers:       modifiers,
	}
}

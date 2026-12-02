package defaultschema

import (
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/vpc/framework/defaultschema"
)

// Deprecated: use yandex/services/vpc/framework/defaultschema.SecurityGroupIds.
func SecurityGroupIds() *schema.SetAttribute {
	return service.SecurityGroupIds()
}

// Deprecated: use yandex/services/vpc/framework/defaultschema.SubnetIds.
func SubnetIds() *schema.SetAttribute {
	return service.SubnetIds()
}

// Deprecated: use yandex/services/vpc/framework/defaultschema.NetworkId.
func NetworkId(modifiers ...planmodifier.String) *schema.StringAttribute {
	return service.NetworkId(modifiers...)
}

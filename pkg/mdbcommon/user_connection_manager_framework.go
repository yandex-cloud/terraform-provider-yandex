package mdbcommon

import (
	"context"

	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mdbv1 "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/v1"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

type UserConnectionManagerModel = service.UserConnectionManagerModel

var UserConnectionManagerAttrTypes = service.UserConnectionManagerAttrTypes

func UserConnectionManagerFrameworkSchema() schema.SingleNestedAttribute {
	return service.UserConnectionManagerFrameworkSchema()
}

func UserConnectionManagerFrameworkDataSourceSchema() datasourceschema.SingleNestedAttribute {
	return service.UserConnectionManagerFrameworkDataSourceSchema()
}

func FlattenUserConnectionManagerFramework(ctx context.Context, ucm *mdbv1.UserConnectionManager, diags *diag.Diagnostics) types.Object {
	return service.FlattenUserConnectionManagerFrameworkWithAttributeTypes(ctx, ucm, diags, UserConnectionManagerAttrTypes)
}

func ExpandUserConnectionManagerFramework(ctx context.Context, o types.Object, diags *diag.Diagnostics) *mdbv1.UserConnectionManager {
	return service.ExpandUserConnectionManagerFramework(ctx, o, diags)
}

func ValidateUserConnectionManagerNotChanged(ctx context.Context, config, state types.Object, configPath path.Path, diags *diag.Diagnostics) {
	service.ValidateUserConnectionManagerNotChanged(ctx, config, state, configPath, diags)
}

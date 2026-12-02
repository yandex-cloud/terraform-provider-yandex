package mdbcommon

import (
	"context"

	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mdbv1 "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/v1"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type ClusterConnectionManagerModel = service.ClusterConnectionManagerModel

var ClusterConnectionManagerAttrTypes = service.ClusterConnectionManagerAttrTypes

func ClusterConnectionManagerFrameworkSchema() schema.SingleNestedAttribute {
	return service.ClusterConnectionManagerFrameworkSchema()
}

func ClusterConnectionManagerFrameworkDataSourceSchema() datasourceschema.SingleNestedAttribute {
	return service.ClusterConnectionManagerFrameworkDataSourceSchema()
}

func ValidateClusterConnectionManagerFromConfig(ctx context.Context, cfg tfsdk.Config, configPath path.Path, diags *diag.Diagnostics) {
	service.ValidateClusterConnectionManagerFromConfig(ctx, cfg, configPath, diags)
}

func ClusterConnectionManagerUpdateMaskPaths(ctx context.Context, plan, state types.Object, updateMaskPrefix string) ([]string, diag.Diagnostics) {
	return service.ClusterConnectionManagerUpdateMaskPaths(ctx, plan, state, updateMaskPrefix)
}

func ExpandClusterConnectionManagerFramework(ctx context.Context, o types.Object, diags *diag.Diagnostics) *mdbv1.ClusterConnectionManager {
	return service.ExpandClusterConnectionManagerFramework(ctx, o, diags)
}

func FlattenClusterConnectionManagerFramework(ctx context.Context, cm *mdbv1.ClusterConnectionManager, diags *diag.Diagnostics) types.Object {
	return service.FlattenClusterConnectionManagerFrameworkWithAttributeTypes(ctx, cm, diags, ClusterConnectionManagerAttrTypes)
}

func FlattenClusterConnectionManagerEnabled(enabled *wrapperspb.BoolValue) types.Bool {
	return service.FlattenClusterConnectionManagerEnabled(enabled)
}

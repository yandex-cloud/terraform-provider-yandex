package mdbcommon

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
	"google.golang.org/genproto/googleapis/type/timeofday"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func ExpandBackupWindow(ctx context.Context, bw types.Object, diags *diag.Diagnostics) *timeofday.TimeOfDay {
	return service.ExpandBackupWindow(ctx, bw, diags)
}

func ExpandResources[V any, T resourceModel[V]](ctx context.Context, o types.Object, diags *diag.Diagnostics) T {
	return service.ExpandResources[V, T](ctx, o, diags)
}

func ExpandEnvironment[T ~int32](unused0_0 context.Context, e types.String, diags *diag.Diagnostics) T {
	return service.ExpandEnvironment[T](unused0_0, e, diags)
}

func ExpandLabels(ctx context.Context, labels types.Map, diags *diag.Diagnostics) map[string]string {
	return service.ExpandLabels(ctx, labels, diags)
}

func ExpandClusterMaintenanceWindow[
	V any,
	VW any,
	VA any,

	WD ~int32,

	T maintenanceWindow[
		V,
		VW, VA,
		WD,
		W, A,
	],

	W weeklyMaintenanceWindow[VW, WD],
	A anytimeMaintenanceWindow[VA],
](ctx context.Context, mw types.Object, diags *diag.Diagnostics) T {
	return service.ExpandClusterMaintenanceWindow[V, VW, VA, WD, T, W, A](ctx, mw, diags)
}

func ExpandBoolWrapper(unused0_0 context.Context, b types.Bool, unused2_0 *diag.Diagnostics) *wrapperspb.BoolValue {
	return service.ExpandBoolWrapper(unused0_0, b, unused2_0)
}

func ExpandStringWrapper(unused0_0 context.Context, s types.String, unused2_0 *diag.Diagnostics) *wrapperspb.StringValue {
	return service.ExpandStringWrapper(unused0_0, s, unused2_0)
}

func ExpandInt64Wrapper(unused0_0 context.Context, in types.Int64, unused2_0 *diag.Diagnostics) *wrapperspb.Int64Value {
	return service.ExpandInt64Wrapper(unused0_0, in, unused2_0)
}

func ExpandDoubleWrapper(unused0_0 context.Context, d types.Float64, unused2_0 *diag.Diagnostics) *wrapperspb.DoubleValue {
	return service.ExpandDoubleWrapper(unused0_0, d, unused2_0)
}

func ExpandSecurityGroupIds(ctx context.Context, sg types.Set, diags *diag.Diagnostics) []string {
	return service.ExpandSecurityGroupIds(ctx, sg, diags)
}

func ExpandFolderId(ctx context.Context, f types.String, providerConfig *config.State, diags *diag.Diagnostics) string {
	return service.ExpandFolderId(ctx, f, providerConfig, diags)
}

func ExpandAccess[T proto.Message](ctx context.Context, cfgAccess types.Object, diags *diag.Diagnostics) T {
	return service.ExpandAccess[T](ctx, cfgAccess, diags)
}

package mdbcommon

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
	"google.golang.org/genproto/googleapis/type/timeofday"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func FlattenResources[V any, T resourceModel[V]](ctx context.Context, r T, diags *diag.Diagnostics) types.Object {
	return service.FlattenResourcesWithAttributeTypes[V, T](ctx, r, diags, ResourceType.AttrTypes)
}

func FlattenBackupWindowStart(ctx context.Context, bws *timeofday.TimeOfDay, diags *diag.Diagnostics) types.Object {
	return service.FlattenBackupWindowStartWithAttributeTypes(ctx, bws, diags, BackupWindowType.AttrTypes)
}

func FlattenBoolWrapper(ctx context.Context, wb *wrapperspb.BoolValue, diags *diag.Diagnostics) types.Bool {
	return service.FlattenBoolWrapper(ctx, wb, diags)
}

func FlattenStringWrapper(ctx context.Context, ws *wrapperspb.StringValue, diags *diag.Diagnostics) types.String {
	return service.FlattenStringWrapper(ctx, ws, diags)
}

func FlattenStringOrNull(s string) types.String {
	return service.FlattenStringOrNull(s)
}

func FlattenSetString(ctx context.Context, ss []string, diags *diag.Diagnostics) types.Set {
	return service.FlattenSetString(ctx, ss, diags)
}

func FlattenListString(ctx context.Context, ss []string, diags *diag.Diagnostics) types.List {
	return service.FlattenListString(ctx, ss, diags)
}

func FlattenMapString(ctx context.Context, ms map[string]string, diags *diag.Diagnostics) types.Map {
	return service.FlattenMapString(ctx, ms, diags)
}

func FlattenMaintenanceWindow[
	V any,
	VW any, VA any,

	WD ~int32,

	W weeklyMaintenanceWindow[VW, WD],
	A anytimeMaintenanceWindow[VA],

	T maintenanceWindow[V, VW, VA, WD, W, A],
](ctx context.Context, mw T, diags *diag.Diagnostics) types.Object {
	return service.FlattenMaintenanceWindowWithAttributeTypes[V, VW, VA, WD, W, A, T](ctx, mw, diags, MaintenanceWindowType.AttrTypes)
}

func FlattenInt64Wrapper(ctx context.Context, pgBrpd *wrapperspb.Int64Value, diags *diag.Diagnostics) types.Int64 {
	return service.FlattenInt64Wrapper(ctx, pgBrpd, diags)
}

func FlattenAccess[T any](ctx context.Context, access protoreflect.Message, attrs map[string]attr.Type, diags *diag.Diagnostics) types.Object {
	return service.FlattenAccess[T](ctx, access, attrs, diags)
}

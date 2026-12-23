package mdb_postgresql_cluster_v2

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	protobuf_adapter "github.com/yandex-cloud/terraform-provider-yandex/pkg/adapters/protobuf"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/datasize"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func flattenPerformanceDiagnostics(ctx context.Context, pd *postgresql.PerformanceDiagnostics, diags *diag.Diagnostics) types.Object {
	if pd == nil {
		return types.ObjectNull(PerformanceDiagnosticsAttrTypes)
	}

	obj, d := types.ObjectValueFrom(
		ctx, PerformanceDiagnosticsAttrTypes, PerformanceDiagnostics{
			Enabled:                    types.BoolValue(pd.Enabled),
			AdvancedMode:               types.BoolValue(pd.AdvancedMode),
			SessionsSamplingInterval:   types.Int64Value(pd.SessionsSamplingInterval),
			StatementsSamplingInterval: types.Int64Value(pd.StatementsSamplingInterval),
		},
	)
	diags.Append(d...)

	return obj
}

// flattenManagedRepack never returns a null object: the API omits ManagedRepack
// for clusters where the feature was never enabled, and a null value in the
// state would leave the computed attribute permanently "(known after apply)"
// in plans (UseStateForUnknown does not copy null state).
func flattenManagedRepack(ctx context.Context, mr *postgresql.ManagedRepack, diags *diag.Diagnostics) types.Object {
	obj, d := types.ObjectValueFrom(
		ctx, ManagedRepackAttrTypes, ManagedRepack{
			Enabled: types.BoolValue(mr.GetEnabled().GetValue()),
		},
	)
	diags.Append(d...)

	return obj
}

func flattenBackupRetainPeriodDays(ctx context.Context, pgBrpd *wrapperspb.Int64Value, diags *diag.Diagnostics) types.Int64 {
	if pgBrpd == nil {
		return types.Int64Null()
	}
	return types.Int64Value(pgBrpd.GetValue())
}

func flattenMapString(ctx context.Context, ms map[string]string, diags *diag.Diagnostics) types.Map {
	obj, d := types.MapValueFrom(ctx, types.StringType, ms)
	diags.Append(d...)
	return obj
}

func flattenBoolWrapper(ctx context.Context, wb *wrapperspb.BoolValue, diags *diag.Diagnostics) types.Bool {
	if wb == nil {
		return types.BoolNull()
	}
	return types.BoolValue(wb.GetValue())
}

func flattenPoolerConfig(ctx context.Context, c *postgresql.ConnectionPoolerConfig, diags *diag.Diagnostics) types.Object {

	pc := PoolerConfig{
		PoolingMode: types.StringValue(c.GetPoolingMode().String()),
	}
	if c.GetPoolDiscard() != nil {
		pc.PoolDiscard = types.BoolValue(c.GetPoolDiscard().GetValue())
	}

	obj, d := types.ObjectValueFrom(ctx, PoolerConfigAttrTypes, pc)
	diags.Append(d...)

	return obj
}

func flattenDiskSizeAutoscaling(ctx context.Context, pgDiskSizeAutoscaling *postgresql.DiskSizeAutoscaling, diags *diag.Diagnostics) types.Object {
	obj, d := types.ObjectValueFrom(
		ctx, DiskSizeAutoscalingAttrTypes, DiskSizeAutoscaling{
			DiskSizeLimit:           types.Int64Value(datasize.ToGigabytes(pgDiskSizeAutoscaling.GetDiskSizeLimit())),
			PlannedUsageThreshold:   types.Int64Value(pgDiskSizeAutoscaling.GetPlannedUsageThreshold()),
			EmergencyUsageThreshold: types.Int64Value(pgDiskSizeAutoscaling.GetEmergencyUsageThreshold()),
		},
	)
	diags.Append(d...)

	return obj
}

func flattenConfig(ctx context.Context, state Config, c *postgresql.ClusterConfig, diags *diag.Diagnostics) types.Object {
	if c == nil {
		diags.AddError("Failed to flatten config.", "Config of cluster can't be nil. It's error in provider")
		return types.ObjectNull(ConfigAttrTypes)
	}

	statePGCfg := state.PostgtgreSQLConfig
	if statePGCfg.IsNull() || statePGCfg.IsUnknown() {
		statePGCfg = flattenPostgresqlConfig(ctx, c.PostgresqlConfig, diags)
	}

	obj, d := types.ObjectValueFrom(ctx, ConfigAttrTypes, Config{
		Version:                types.StringValue(c.Version),
		Resources:              mdbcommon.FlattenResources(ctx, c.Resources, diags),
		Access:                 mdbcommon.FlattenAccess[Access](ctx, c.Access.ProtoReflect(), accessAttrTypes, diags),
		PerformanceDiagnostics: flattenPerformanceDiagnostics(ctx, c.PerformanceDiagnostics, diags),
		BackupRetainPeriodDays: flattenBackupRetainPeriodDays(ctx, c.BackupRetainPeriodDays, diags),
		BackupWindowStart:      mdbcommon.FlattenBackupWindowStart(ctx, c.BackupWindowStart, diags),
		PoolerConfig:           flattenPoolerConfig(ctx, c.GetPoolerConfig(), diags),
		DiskSizeAutoscaling:    flattenDiskSizeAutoscaling(ctx, c.GetDiskSizeAutoscaling(), diags),
		PostgtgreSQLConfig:     statePGCfg,
		ConnectionManager:      mdbcommon.FlattenClusterConnectionManagerFramework(ctx, c.GetConnectionManager(), diags),
		BalancerConfig:         flattenBalancerConfig(ctx, state.BalancerConfig, c.GetBalancerConfig(), diags),
		ManagedRepack:          flattenManagedRepack(ctx, c.GetManagedRepack(), diags),
		ClientTLSMode:          flattenClientTLSMode(c.GetClientTlsMode()),
	})
	diags.Append(d...)
	return obj
}

func flattenPostgresqlConfig(ctx context.Context, c postgresql.ClusterConfig_PostgresqlConfig, diags *diag.Diagnostics) mdbcommon.SettingsMapValue {

	a := protobuf_adapter.NewProtobufMapDataAdapter()
	uc := mdbcommon.GetUserConfig(ctx, c, "postgresql_config", diags)
	if diags.HasError() {
		return NewPgSettingsMapNull()
	}

	attrs := a.Extract(ctx, uc, diags)
	if diags.HasError() {
		return NewPgSettingsMapNull()
	}

	attrsPresent := make(map[string]attr.Value)
	for attr, val := range attrs {
		if ok := mdbcommon.IsAttrZeroValue(val, diags); !ok {
			attrsPresent[attr] = val
		}

		if diags.HasError() {
			diags.AddError("Flatten PostgreSQL Config Erorr", fmt.Sprintf("Can't check zero attribute %s", attr))
		}
	}

	mv, d := NewPgSettingsMapValue(attrsPresent)
	diags.Append(d...)
	return mv
}

func flattenClientTLSMode(mode postgresql.ClientTLSMode) types.String {
	return types.StringValue(mode.String())
}

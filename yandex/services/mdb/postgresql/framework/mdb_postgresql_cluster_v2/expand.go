package mdb_postgresql_cluster_v2

import (
	"context"
	"fmt"
	"reflect"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	mdbcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"

	protobuf_adapter "github.com/yandex-cloud/terraform-provider-yandex/pkg/adapters/protobuf"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/datasize"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/validate"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	anytimeType = "ANYTIME"
	weeklyType  = "WEEKLY"
)

func expandPerformanceDiagnostics(ctx context.Context, pd types.Object, diags *diag.Diagnostics) *postgresql.PerformanceDiagnostics {
	if pd.IsNull() || pd.IsUnknown() {
		return nil
	}
	var pdConf PerformanceDiagnostics

	diags.Append(pd.As(ctx, &pdConf, datasize.DefaultOpts)...)
	if diags.HasError() {
		return nil
	}

	return &postgresql.PerformanceDiagnostics{
		Enabled:                    pdConf.Enabled.ValueBool(),
		AdvancedMode:               pdConf.AdvancedMode.ValueBool(),
		SessionsSamplingInterval:   pdConf.SessionsSamplingInterval.ValueInt64(),
		StatementsSamplingInterval: pdConf.StatementsSamplingInterval.ValueInt64(),
	}
}

func expandManagedRepack(ctx context.Context, mr types.Object, diags *diag.Diagnostics) *postgresql.ManagedRepack {
	if mr.IsNull() || mr.IsUnknown() {
		return nil
	}
	var mrConf ManagedRepack

	diags.Append(mr.As(ctx, &mrConf, datasize.DefaultOpts)...)
	if diags.HasError() {
		return nil
	}

	return &postgresql.ManagedRepack{
		Enabled: expandBoolWrapper(ctx, mrConf.Enabled, diags),
	}
}

func expandBackupRetainPeriodDays(ctx context.Context, cfgBws types.Int64, diags *diag.Diagnostics) *wrapperspb.Int64Value {
	var pgBws *wrapperspb.Int64Value
	if !cfgBws.IsNull() && !cfgBws.IsUnknown() {
		pgBws = &wrapperspb.Int64Value{
			Value: cfgBws.ValueInt64(),
		}
	}

	return pgBws
}

func expandBoolWrapper(_ context.Context, b types.Bool, _ *diag.Diagnostics) *wrapperspb.BoolValue {
	if b.IsNull() || b.IsUnknown() {
		return nil
	}

	return wrapperspb.Bool(b.ValueBool())
}

var pgVersionConfigs = map[string]postgresql.ConfigSpec_PostgresqlConfig{
	"14":    &postgresql.ConfigSpec_PostgresqlConfig_14{},
	"14-1c": &postgresql.ConfigSpec_PostgresqlConfig_14_1C{},
	"15":    &postgresql.ConfigSpec_PostgresqlConfig_15{},
	"15-1c": &postgresql.ConfigSpec_PostgresqlConfig_15_1C{},
	"16":    &postgresql.ConfigSpec_PostgresqlConfig_16{},
	"16-1c": &postgresql.ConfigSpec_PostgresqlConfig_16_1C{},
	"17":    &postgresql.ConfigSpec_PostgresqlConfig_17{},
	"17-1c": &postgresql.ConfigSpec_PostgresqlConfig_17_1C{},
	"18":    &postgresql.ConfigSpec_PostgresqlConfig_18{},
	"18-1c": &postgresql.ConfigSpec_PostgresqlConfig_18_1C{},
	"19":    &postgresql.ConfigSpec_PostgresqlConfig_19{},
	"19-1c": &postgresql.ConfigSpec_PostgresqlConfig_19_1C{},
}

func expandPostgresqlConfig(
	ctx context.Context,
	version string, config mdbcommon.SettingsMapValue,
	diags *diag.Diagnostics,
) postgresql.ConfigSpec_PostgresqlConfig {

	a := protobuf_adapter.NewProtobufMapDataAdapter()

	if pgVersionConfigs[version] == nil {
		diags.AddError("Failed to expand PostgreSQL config.", fmt.Sprintf("unsupported version %s.", version))
		return nil
	}

	pgConf := reflect.New(reflect.TypeOf(pgVersionConfigs[version]).Elem()).Interface()
	if diags.HasError() {
		return nil
	}

	attrs := config.PrimitiveElements(ctx, diags)
	a.Fill(ctx, pgConf, attrs, diags)

	return pgConf.(postgresql.ConfigSpec_PostgresqlConfig)
}

func expandPoolerConfig(ctx context.Context, pCfg types.Object, diags *diag.Diagnostics) *postgresql.ConnectionPoolerConfig {

	pc := &postgresql.ConnectionPoolerConfig{}

	var pcModel PoolerConfig
	diags.Append(pCfg.As(ctx, &pcModel, basetypes.ObjectAsOptions{
		UnhandledNullAsEmpty:    true,
		UnhandledUnknownAsEmpty: true,
	})...)
	if diags.HasError() {
		return nil
	}

	if pd := pcModel.PoolDiscard; !pd.IsNull() && !pd.IsUnknown() {
		pc.SetPoolDiscard(wrapperspb.Bool(pd.ValueBool()))
	}

	if pm := pcModel.PoolingMode; !pm.IsNull() && !pm.IsUnknown() {
		pc.SetPoolingMode(
			postgresql.ConnectionPoolerConfig_PoolingMode(
				postgresql.ConnectionPoolerConfig_PoolingMode_value[pm.ValueString()],
			),
		)
	}

	return pc
}

// TODO: send to api not null structure when fix api
func expandDiskSizeAutoscaling(ctx context.Context, diskSizeAutoscaling types.Object, diags *diag.Diagnostics) *postgresql.DiskSizeAutoscaling {
	if diskSizeAutoscaling.IsNull() || diskSizeAutoscaling.IsUnknown() {
		return nil
	}

	var ds DiskSizeAutoscaling
	if diags.Append(diskSizeAutoscaling.As(ctx, &ds, datasize.DefaultOpts)...); diags.HasError() {
		return nil
	}

	// set attributes PlannedUsageThreshold or EmergencyUsageThreshold to 0 if null
	return &postgresql.DiskSizeAutoscaling{
		DiskSizeLimit:           datasize.ToBytes(ds.DiskSizeLimit.ValueInt64()),
		EmergencyUsageThreshold: ds.EmergencyUsageThreshold.ValueInt64(),
		PlannedUsageThreshold:   ds.PlannedUsageThreshold.ValueInt64(),
	}
}

func expandConfig(ctx context.Context, c types.Object, diags *diag.Diagnostics) *postgresql.ConfigSpec {
	var configSpec Config
	diags.Append(c.As(ctx, &configSpec, datasize.DefaultOpts)...)
	if diags.HasError() {
		return nil
	}

	return &postgresql.ConfigSpec{
		Version:                configSpec.Version.ValueString(),
		Resources:              mdbcommon.ExpandResources[postgresql.Resources](ctx, configSpec.Resources, diags),
		Access:                 mdbcommon.ExpandAccess[*postgresql.Access](ctx, configSpec.Access, diags),
		PerformanceDiagnostics: expandPerformanceDiagnostics(ctx, configSpec.PerformanceDiagnostics, diags),
		BackupRetainPeriodDays: expandBackupRetainPeriodDays(ctx, configSpec.BackupRetainPeriodDays, diags),
		BackupWindowStart:      mdbcommon.ExpandBackupWindow(ctx, configSpec.BackupWindowStart, diags),
		PostgresqlConfig:       expandPostgresqlConfig(ctx, configSpec.Version.ValueString(), configSpec.PostgtgreSQLConfig, diags),
		PoolerConfig:           expandPoolerConfig(ctx, configSpec.PoolerConfig, diags),
		DiskSizeAutoscaling:    expandDiskSizeAutoscaling(ctx, configSpec.DiskSizeAutoscaling, diags),
		ConnectionManager:      mdbcommon.ExpandClusterConnectionManagerFramework(ctx, configSpec.ConnectionManager, diags),
		BalancerConfig:         expandBalancerConfig(ctx, configSpec.BalancerConfig, diags),
		ManagedRepack:          expandManagedRepack(ctx, configSpec.ManagedRepack, diags),
		ClientTlsMode:          expandClientTLSMode(configSpec.ClientTLSMode, diags),
	}
}

func expandFolderId(ctx context.Context, f types.String, providerConfig *config.State, diags *diag.Diagnostics) string {
	folderID, d := validate.FolderID(f, providerConfig)
	diags.Append(d)
	return folderID
}

func expandClientTLSMode(mode types.String, diags *diag.Diagnostics) postgresql.ClientTLSMode {
	if mode.IsNull() || mode.IsUnknown() {
		return postgresql.ClientTLSMode_CLIENT_TLS_MODE_UNSPECIFIED
	}

	value, ok := postgresql.ClientTLSMode_value[mode.ValueString()]
	if !ok {
		diags.AddError("Invalid client TLS mode", fmt.Sprintf("Unknown client TLS mode %q.", mode.ValueString()))
	}
	return postgresql.ClientTLSMode(value)
}

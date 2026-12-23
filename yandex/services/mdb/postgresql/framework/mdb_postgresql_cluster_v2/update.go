package mdb_postgresql_cluster_v2

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/datasize"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/wrappers"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/postgresql/internal/balancer"
	mdbcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
	"google.golang.org/genproto/protobuf/field_mask"
	"google.golang.org/protobuf/proto"
)

func prepareVersionUpdateRequest(state, plan *Cluster) (*postgresql.UpdateClusterRequest, diag.Diagnostics) {

	const versionAttr = "version"

	var diags diag.Diagnostics

	sv := state.Config.Attributes()[versionAttr]
	pv := plan.Config.Attributes()[versionAttr]

	if pv.Equal(sv) {
		return nil, diags
	}

	pvVal, ok := pv.(types.String)
	if !ok {
		diags.AddError("Invalid version", "Version must be a string")
		return nil, diags
	}

	return &postgresql.UpdateClusterRequest{
		ClusterId: state.Id.ValueString(),
		ConfigSpec: &postgresql.ConfigSpec{
			Version: pvVal.ValueString(),
		},
		UpdateMask: &field_mask.FieldMask{Paths: []string{"config_spec.version"}},
	}, diags
}

func prepareUpdateRequest(ctx context.Context, state, plan *Cluster) (*postgresql.UpdateClusterRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	request := &postgresql.UpdateClusterRequest{
		ClusterId:  state.Id.ValueString(),
		UpdateMask: &field_mask.FieldMask{},
	}

	if !plan.Name.Equal(state.Name) {
		request.SetName(plan.Name.ValueString())
		request.UpdateMask.Paths = append(request.UpdateMask.Paths, "name")
	}

	if !plan.Description.Equal(state.Description) {
		request.SetDescription(plan.Description.ValueString())
		request.UpdateMask.Paths = append(request.UpdateMask.Paths, "description")
	}

	if !plan.Labels.Equal(state.Labels) {
		request.SetLabels(mdbcommon.ExpandLabels(ctx, plan.Labels, &diags))
		request.UpdateMask.Paths = append(request.UpdateMask.Paths, "labels")
	}

	if !plan.Config.Equal(state.Config) {
		var planConfig Config
		diags := plan.Config.As(ctx, &planConfig, datasize.DefaultOpts)
		if diags.HasError() {
			return nil, diags
		}
		var stateConfig Config
		diags = state.Config.As(ctx, &stateConfig, datasize.DefaultOpts)
		if diags.HasError() {
			return nil, diags
		}

		config, updateMaskPaths, diags := prepareConfigChange(ctx, &planConfig, &stateConfig)
		if diags.HasError() {
			return nil, diags
		}

		request.SetConfigSpec(config)
		request.UpdateMask.Paths = append(request.UpdateMask.Paths, updateMaskPaths...)
	}

	if !plan.DeletionProtection.Equal(state.DeletionProtection) {
		request.SetDeletionProtection(plan.DeletionProtection.ValueBool())
		request.UpdateMask.Paths = append(request.UpdateMask.Paths, "deletion_protection")
	}

	if !plan.SecurityGroupIds.Equal(state.SecurityGroupIds) {
		request.SetSecurityGroupIds(mdbcommon.ExpandSecurityGroupIds(ctx, plan.SecurityGroupIds, &diags))
		request.UpdateMask.Paths = append(request.UpdateMask.Paths, "security_group_ids")
	}

	if !plan.MaintenanceWindow.Equal(state.MaintenanceWindow) || !plan.MaintenanceWindows.Equal(state.MaintenanceWindows) {
		target := maintenance.Expand(ctx, plan.MaintenanceWindows, plan.MaintenanceWindow, &diags)
		var priorDiagnostics diag.Diagnostics
		prior := maintenance.Expand(ctx, state.MaintenanceWindows, state.MaintenanceWindow, &priorDiagnostics)
		// Flattened drift may be valid API data outside today's input rules.
		// A changed representation still writes the full explicitly planned schedule.
		if target != nil && (priorDiagnostics.HasError() || !proto.Equal(prior, target)) {
			request.MaintenanceWindows = target
			request.UpdateMask.Paths = append(request.UpdateMask.Paths, "maintenance_windows")
		}
	}

	return request, diags
}

func getPostgreSQLConfigFieldName(version string) string {
	return "postgresql_config_" + strings.Replace(version, "-", "_", -1)
}

func getAttrNamesFromConfigPGConfig(state *Config, diags *diag.Diagnostics) map[string]struct{} {

	attrs := make(map[string]struct{})
	if state.PostgtgreSQLConfig.IsNull() || state.PostgtgreSQLConfig.IsUnknown() {
		return attrs
	}

	for attr := range state.PostgtgreSQLConfig.Elements() {
		attrs[attr] = struct{}{}
	}

	return attrs
}

func prepareConfigChange(ctx context.Context, plan, state *Config) (*postgresql.ConfigSpec, []string, diag.Diagnostics) {
	var updateMaskPaths []string
	config := &postgresql.ConfigSpec{}
	diags := diag.Diagnostics{}

	if wrappers.IsPresent(plan.ClientTLSMode) && !plan.ClientTLSMode.Equal(state.ClientTLSMode) {
		config.SetClientTlsMode(expandClientTLSMode(plan.ClientTLSMode, &diags))
		updateMaskPaths = append(updateMaskPaths, "config_spec.client_tls_mode")
	}

	if !plan.Resources.Equal(state.Resources) {
		config.SetResources(mdbcommon.ExpandResources[postgresql.Resources](ctx, plan.Resources, &diags))
		updateMaskPaths = append(updateMaskPaths, "config_spec.resources")
	}

	if !plan.Access.Equal(state.Access) {
		config.SetAccess(mdbcommon.ExpandAccess[*postgresql.Access](ctx, plan.Access, &diags))

		var planAccess, stateAccess mdbcommon.Access
		diags.Append(state.Access.As(ctx, &stateAccess, datasize.UnhandledOpts)...)
		diags.Append(plan.Access.As(ctx, &planAccess, datasize.UnhandledOpts)...)

		if !planAccess.WebSql.Equal(stateAccess.WebSql) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.access.web_sql")
		}
		if !planAccess.DataLens.Equal(stateAccess.DataLens) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.access.data_lens")
		}
		if !planAccess.DataTransfer.Equal(stateAccess.DataTransfer) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.access.data_transfer")
		}
		if !planAccess.Serverless.Equal(stateAccess.Serverless) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.access.serverless")
		}
		if !planAccess.YandexQuery.Equal(stateAccess.YandexQuery) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.access.yandex_query")
		}
	}

	if !plan.PerformanceDiagnostics.Equal(state.PerformanceDiagnostics) {
		config.SetPerformanceDiagnostics(expandPerformanceDiagnostics(ctx, plan.PerformanceDiagnostics, &diags))

		var planPD, statePD PerformanceDiagnostics
		diags.Append(state.PerformanceDiagnostics.As(ctx, &statePD, datasize.UnhandledOpts)...)
		diags.Append(plan.PerformanceDiagnostics.As(ctx, &planPD, datasize.UnhandledOpts)...)

		if !planPD.Enabled.Equal(statePD.Enabled) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.performance_diagnostics.enabled")
		}
		if !planPD.AdvancedMode.Equal(statePD.AdvancedMode) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.performance_diagnostics.advanced_mode")
		}
		if !planPD.SessionsSamplingInterval.Equal(statePD.SessionsSamplingInterval) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.performance_diagnostics.sessions_sampling_interval")
		}
		if !planPD.StatementsSamplingInterval.Equal(statePD.StatementsSamplingInterval) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.performance_diagnostics.statements_sampling_interval")
		}
	}

	if !plan.BackupRetainPeriodDays.Equal(state.BackupRetainPeriodDays) {
		config.SetBackupRetainPeriodDays(expandBackupRetainPeriodDays(ctx, plan.BackupRetainPeriodDays, &diags))
		updateMaskPaths = append(updateMaskPaths, "config_spec.backup_retain_period_days")
	}

	if !plan.BackupWindowStart.Equal(state.BackupWindowStart) {
		config.SetBackupWindowStart(mdbcommon.ExpandBackupWindow(ctx, plan.BackupWindowStart, &diags))
		updateMaskPaths = append(updateMaskPaths, "config_spec.backup_window_start")
	}

	if !plan.PoolerConfig.Equal(state.PoolerConfig) {
		config.SetPoolerConfig(expandPoolerConfig(ctx, plan.PoolerConfig, &diags))

		var planPooler, statePooler PoolerConfig
		diags.Append(state.PoolerConfig.As(ctx, &statePooler, datasize.UnhandledOpts)...)
		diags.Append(plan.PoolerConfig.As(ctx, &planPooler, datasize.UnhandledOpts)...)

		if !planPooler.PoolingMode.Equal(statePooler.PoolingMode) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.pooler_config.pooling_mode")
		}
		if !planPooler.PoolDiscard.Equal(statePooler.PoolDiscard) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.pooler_config.pool_discard")
		}
	}

	if !plan.DiskSizeAutoscaling.Equal(state.DiskSizeAutoscaling) {
		config.SetDiskSizeAutoscaling(expandDiskSizeAutoscaling(ctx, plan.DiskSizeAutoscaling, &diags))

		var planDSA, stateDSA DiskSizeAutoscaling
		diags.Append(state.DiskSizeAutoscaling.As(ctx, &stateDSA, datasize.UnhandledOpts)...)
		diags.Append(plan.DiskSizeAutoscaling.As(ctx, &planDSA, datasize.UnhandledOpts)...)

		if !planDSA.DiskSizeLimit.Equal(stateDSA.DiskSizeLimit) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.disk_size_autoscaling.disk_size_limit")
		}
		if !planDSA.PlannedUsageThreshold.Equal(stateDSA.PlannedUsageThreshold) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.disk_size_autoscaling.planned_usage_threshold")
		}
		if !planDSA.EmergencyUsageThreshold.Equal(stateDSA.EmergencyUsageThreshold) {
			updateMaskPaths = append(updateMaskPaths, "config_spec.disk_size_autoscaling.emergency_usage_threshold")
		}
	}

	if !plan.ConnectionManager.Equal(state.ConnectionManager) {
		config.SetConnectionManager(mdbcommon.ExpandClusterConnectionManagerFramework(ctx, plan.ConnectionManager, &diags))
		cmPaths, d := mdbcommon.ClusterConnectionManagerUpdateMaskPaths(ctx, plan.ConnectionManager, state.ConnectionManager, "config_spec.connection_manager.")
		diags.Append(d...)
		updateMaskPaths = append(updateMaskPaths, cmPaths...)
	}

	if !plan.BalancerConfig.Equal(state.BalancerConfig) {
		target := expandBalancerConfig(ctx, plan.BalancerConfig, &diags)
		prior := expandBalancerConfig(ctx, state.BalancerConfig, &diags)
		patch, paths := balancer.ChangedConfig(prior, target)
		config.SetBalancerConfig(patch)
		updateMaskPaths = append(updateMaskPaths, paths...)
	}

	if !plan.ManagedRepack.Equal(state.ManagedRepack) {
		config.SetManagedRepack(expandManagedRepack(ctx, plan.ManagedRepack, &diags))
		updateMaskPaths = append(updateMaskPaths, "config_spec.managed_repack.enabled")
	}

	if !plan.PostgtgreSQLConfig.Equal(state.PostgtgreSQLConfig) {
		config.SetPostgresqlConfig(expandPostgresqlConfig(ctx, plan.Version.ValueString(), plan.PostgtgreSQLConfig, &diags))

		attrsState := getAttrNamesFromConfigPGConfig(state, &diags)
		attrsPlan := getAttrNamesFromConfigPGConfig(plan, &diags)

		maps.Copy(attrsPlan, attrsState)
		for attr := range attrsPlan {
			updateMaskPaths = append(updateMaskPaths, fmt.Sprintf("config_spec.%s.%s", getPostgreSQLConfigFieldName(plan.Version.ValueString()), attr))
		}
	}

	return config, updateMaskPaths, diags
}

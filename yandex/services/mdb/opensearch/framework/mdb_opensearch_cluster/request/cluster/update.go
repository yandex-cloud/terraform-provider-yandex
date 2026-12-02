package cluster

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/opensearch/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/opensearch/framework/mdb_opensearch_cluster/model"
	mdbcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
	"google.golang.org/genproto/protobuf/field_mask"
)

func PrepareUpdateParamsRequest(ctx context.Context, state, plan *model.OpenSearch, adminPasswordWo types.String) (*opensearch.UpdateClusterRequest, diag.Diagnostics) {
	clusterID := state.ID.ValueString()

	var diags diag.Diagnostics
	req := &opensearch.UpdateClusterRequest{
		ClusterId:  clusterID,
		UpdateMask: &field_mask.FieldMask{},
	}

	if !plan.Name.Equal(state.Name) {
		req.Name = plan.Name.ValueString()
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "name")
	}

	if plan.Description.ValueString() != state.Description.ValueString() {
		req.Description = plan.Description.ValueString()
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "description")
	}

	if !plan.Labels.Equal(state.Labels) {
		labels := make(map[string]string, len(plan.Labels.Elements()))
		diags := plan.Labels.ElementsAs(ctx, &labels, false)
		if diags.HasError() {
			return nil, diags
		}

		req.Labels = labels
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "labels")
	}

	if !plan.Config.Equal(state.Config) {
		planConfig, stateConfig, diags := model.ParseGenerics(ctx, plan, state, model.ParseConfig)
		if diags.HasError() {
			return nil, diags
		}

		config, updateMaskPaths, diags := prepareConfigChange(ctx, planConfig, stateConfig, adminPasswordWo)
		if diags.HasError() {
			return nil, diags
		}

		req.ConfigSpec = config
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, updateMaskPaths...)
	}

	if !plan.SecurityGroupIDs.Equal(state.SecurityGroupIDs) {
		var diags diag.Diagnostics
		securityGroupIds := mdbcommon.ExpandSecurityGroupIds(ctx, plan.SecurityGroupIDs, &diags)
		if diags.HasError() {
			return nil, diags
		}
		req.SecurityGroupIds = securityGroupIds
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "security_group_ids")
	}

	//this condition should be like this because of nil and "" are similar business values
	if plan.ServiceAccountID.ValueString() != state.ServiceAccountID.ValueString() {
		req.ServiceAccountId = plan.ServiceAccountID.ValueString()
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "service_account_id")
	}

	if !plan.DeletionProtection.IsUnknown() && !plan.DeletionProtection.Equal(state.DeletionProtection) {
		req.DeletionProtection = plan.DeletionProtection.ValueBool()
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "deletion_protection")
	}

	if windows := maintenance.ChangedSchedule(ctx, state.MaintenanceWindows, state.MaintenanceWindow, plan.MaintenanceWindows, plan.MaintenanceWindow, &diags); windows != nil {
		req.MaintenanceWindows = windows
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "maintenance_windows")
	}

	if diags.HasError() {
		return nil, diags
	}
	if len(req.UpdateMask.Paths) == 0 {
		return nil, diag.Diagnostics{}
	}

	return req, diag.Diagnostics{}
}

func prepareConfigChange(ctx context.Context, plan, state *model.Config, adminPasswordWo types.String) (*opensearch.ConfigUpdateSpec, []string, diag.Diagnostics) {
	var updateMaskPaths []string
	config := &opensearch.ConfigUpdateSpec{}
	diags := diag.Diagnostics{}

	if !plan.Version.IsUnknown() && !plan.Version.Equal(state.Version) {
		config.Version = plan.Version.ValueString()
		updateMaskPaths = append(updateMaskPaths, "config_spec.version")
	}

	// do not check !AdminPassword.IsUnknown() because of planModifier useStateForUnknown
	if !plan.AdminPassword.IsNull() && !plan.AdminPassword.Equal(state.AdminPassword) {
		config.AdminPassword = plan.AdminPassword.ValueString()
		updateMaskPaths = append(updateMaskPaths, "config_spec.admin_password")
	}

	if !plan.AdminPasswordWoVersion.IsNull() && !plan.AdminPasswordWoVersion.Equal(state.AdminPasswordWoVersion) {
		if adminPasswordWo.IsNull() || adminPasswordWo.IsUnknown() {
			diags.AddError(
				"Missing OpenSearch admin password",
				"config.admin_password_wo must be configured when config.admin_password_wo_version changes",
			)
			return nil, nil, diags
		}

		config.AdminPassword = adminPasswordWo.ValueString()
		updateMaskPaths = append(updateMaskPaths, "config_spec.admin_password")
	}

	//NOTE: all node_groups will be updated by different requests, so we skip it here and updates only plugins list
	planOpenSearchBlock, stateOpenSearchBlock, d := model.ParseGenerics(ctx, plan, state, model.ParseOpenSearchSubConfig)
	diags.Append(d...)
	if diags.HasError() {
		return nil, nil, diags
	}

	if !planOpenSearchBlock.Config.IsUnknown() && !planOpenSearchBlock.Config.Equal(stateOpenSearchBlock.Config) {
		config2, config2UpdateMask, diags := model.PrepareUpdateOpenSearchConfig2(ctx, planOpenSearchBlock.Config, stateOpenSearchBlock.Config)
		if diags.HasError() {
			return nil, nil, diags
		}

		if len(config2UpdateMask) > 0 {
			config.OpensearchSpec = &opensearch.OpenSearchClusterUpdateSpec{}
			config.OpensearchSpec.Config = &opensearch.OpenSearchClusterUpdateSpec_OpensearchConfig_2{OpensearchConfig_2: config2}
			for _, m := range config2UpdateMask {
				updateMaskPaths = append(updateMaskPaths, fmt.Sprintf("config_spec.opensearch_spec.opensearch_config_2.%s", m))
			}
		}
	}

	if !planOpenSearchBlock.Plugins.IsUnknown() && !planOpenSearchBlock.Plugins.Equal(stateOpenSearchBlock.Plugins) {
		plugins := make([]string, 0, len(planOpenSearchBlock.Plugins.Elements()))
		diags.Append(planOpenSearchBlock.Plugins.ElementsAs(ctx, &plugins, false)...)
		if diags.HasError() {
			return nil, nil, diags
		}

		if config.OpensearchSpec == nil {
			config.OpensearchSpec = &opensearch.OpenSearchClusterUpdateSpec{}
		}
		config.OpensearchSpec.Plugins = plugins
		updateMaskPaths = append(updateMaskPaths, "config_spec.opensearch_spec.plugins")
	}

	//NOTE: dashboards contains only node_groups so we can skip it here

	if !plan.Access.Equal(state.Access) {
		planAccess, diags := model.ParseAccess(ctx, plan)
		if diags.HasError() {
			return nil, nil, diags
		}

		stateAccess, diags := model.ParseAccess(ctx, state)
		if diags.HasError() {
			return nil, nil, diags
		}

		updateMaskPaths = append(updateMaskPaths, "config_spec.access")
		access := &opensearch.Access{}

		if !planAccess.DataTransfer.Equal(stateAccess.DataTransfer) {
			access.DataTransfer = planAccess.DataTransfer.ValueBool()
		}

		if !planAccess.Serverless.Equal(stateAccess.Serverless) {
			access.Serverless = planAccess.Serverless.ValueBool()
		}

		config.Access = access
	}

	if !plan.AuditLog.IsUnknown() && !plan.AuditLog.Equal(state.AuditLog) {
		auditLog, auditLogUpdateMask, diags := model.PrepareUpdateAuditLog(ctx, plan.AuditLog, state.AuditLog)
		if diags.HasError() {
			return nil, nil, diags
		}
		if len(auditLogUpdateMask) > 0 {
			config.AuditLog = auditLog
			for _, m := range auditLogUpdateMask {
				updateMaskPaths = append(updateMaskPaths, fmt.Sprintf("config_spec.audit_log.%s", m))
			}
		}
	}

	return config, updateMaskPaths, diags
}

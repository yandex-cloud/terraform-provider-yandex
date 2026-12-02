package cluster

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/opensearch/v1"
	mdbcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"

	osconfig "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/opensearch/v1/config"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/validate"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/opensearch/framework/mdb_opensearch_cluster/model"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/opensearch/framework/mdb_opensearch_cluster/request/nodegroups"
)

func PrepareCreateRequest(ctx context.Context, plan *model.OpenSearch, adminPasswordWo types.String, providerConfig *config.State) (*opensearch.CreateClusterRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}

	// o.providerConfig.ProviderState.FolderID -- as default FolderID if not specified
	folderID, d := validate.FolderID(plan.FolderID, providerConfig)
	diags.Append(d)
	if diags.HasError() {
		return nil, diags
	}

	var labels map[string]string
	if !(plan.Labels.IsUnknown() || plan.Labels.IsNull()) {
		diags.Append(plan.Labels.ElementsAs(ctx, &labels, false)...)
		if diags.HasError() {
			return nil, diags
		}
	}

	env := mdbcommon.ExpandEnvironment[opensearch.Cluster_Environment](ctx, plan.Environment, &diags)
	if diags.HasError() {
		return nil, diags
	}

	config, diags := prepareConfigCreateSpec(ctx, plan, adminPasswordWo)
	if diags.HasError() {
		return nil, diags
	}

	// o.providerConfig.ProviderState.Endpoint -- to restrict network_id (in compute network_id is required)
	networkID, d := mdbcommon.NetworkId(plan.NetworkID, providerConfig)
	diags.Append(d)
	if diags.HasError() {
		return nil, diags
	}

	securityGroupIds := mdbcommon.ExpandSecurityGroupIds(ctx, plan.SecurityGroupIDs, &diags)
	if diags.HasError() {
		return nil, diags
	}

	diskEncryptionKeyID := mdbcommon.ExpandStringWrapper(ctx, plan.DiskEncryptionKeyID, &diags)
	if diags.HasError() {
		return nil, diags
	}

	req := &opensearch.CreateClusterRequest{
		FolderId:            folderID,
		Name:                plan.Name.ValueString(),
		Description:         plan.Description.ValueString(),
		Labels:              labels,
		Environment:         env,
		ConfigSpec:          config,
		NetworkId:           networkID,
		SecurityGroupIds:    securityGroupIds,
		ServiceAccountId:    plan.ServiceAccountID.ValueString(),
		DeletionProtection:  plan.DeletionProtection.ValueBool(),
		MaintenanceWindows:  maintenance.ExpandSchedule(ctx, plan.MaintenanceWindows, plan.MaintenanceWindow, &diags),
		DiskEncryptionKeyId: diskEncryptionKeyID,
	}

	return req, diags
}

func prepareConfigCreateSpec(ctx context.Context, plan *model.OpenSearch, adminPasswordWo types.String) (*opensearch.ConfigCreateSpec, diag.Diagnostics) {
	config, diags := model.ParseConfig(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}
	adminPassword := config.AdminPassword.ValueString()
	if !adminPasswordWo.IsNull() && !adminPasswordWo.IsUnknown() {
		adminPassword = adminPasswordWo.ValueString()
	}

	access, diags := tryToAccess(ctx, config)
	if diags.HasError() {
		return nil, diags
	}

	if config.OpenSearch.IsNull() || config.OpenSearch.IsUnknown() {
		diags.AddError("config.opensearch is required", "")
		return nil, diags
	}

	openSearchBlock, diags := model.ParseOpenSearchSubConfig(ctx, config)
	if diags.HasError() {
		return nil, diags
	}

	var plugins []string
	if !(openSearchBlock.Plugins.IsUnknown() || openSearchBlock.Plugins.IsNull()) {
		plugins = make([]string, 0, len(openSearchBlock.Plugins.Elements()))
		diags.Append(openSearchBlock.Plugins.ElementsAs(ctx, &plugins, false)...)
		if diags.HasError() {
			return nil, diags
		}
	}

	nodeGroups, diags := nodegroups.PrepareOpenSearchCreate(ctx, openSearchBlock)
	if diags.HasError() {
		return nil, diags
	}

	var osCreateSpecCfg2 *opensearch.OpenSearchCreateSpec_OpensearchConfig_2
	if !(openSearchBlock.Config.IsUnknown() || openSearchBlock.Config.IsNull()) {
		cfg2, diags := model.PrepareCreateOpenSearchConfig2(ctx, openSearchBlock.Config)
		if diags.HasError() {
			return nil, diags
		}
		osCreateSpecCfg2 = &opensearch.OpenSearchCreateSpec_OpensearchConfig_2{OpensearchConfig_2: cfg2}
	}

	opensearchSpec := &opensearch.OpenSearchCreateSpec{
		NodeGroups: nodeGroups,
		Plugins:    plugins,
		Config:     osCreateSpecCfg2,
	}

	var auditLog *osconfig.AuditLog
	if !(config.AuditLog.IsUnknown() || config.AuditLog.IsNull()) {
		auditLog, diags = model.PrepareCreateAuditLog(ctx, config.AuditLog)
		if diags.HasError() {
			return nil, diags
		}
	}

	if config.Dashboards.IsNull() || config.Dashboards.IsUnknown() {
		return &opensearch.ConfigCreateSpec{
			Access:         access,
			AdminPassword:  adminPassword,
			Version:        config.Version.ValueString(),
			OpensearchSpec: opensearchSpec,
			AuditLog:       auditLog,
		}, diags
	}

	dashboardsBlock, diags := model.ParseDashboardSubConfig(ctx, config)
	if diags.HasError() {
		return nil, diags
	}

	dashboardsNodeGroups, diags := nodegroups.PrepareDashboardsCreate(ctx, dashboardsBlock)
	if diags.HasError() {
		return nil, diags
	}

	dashboardsSpec := &opensearch.DashboardsCreateSpec{
		NodeGroups: dashboardsNodeGroups,
	}

	return &opensearch.ConfigCreateSpec{
		Access:         access,
		AdminPassword:  adminPassword,
		Version:        config.Version.ValueString(),
		OpensearchSpec: opensearchSpec,
		DashboardsSpec: dashboardsSpec,
		AuditLog:       auditLog,
	}, diags
}

func tryToAccess(ctx context.Context, cfg *model.Config) (*opensearch.Access, diag.Diagnostics) {
	if cfg.Access.IsUnknown() || cfg.Access.IsNull() {
		return nil, diag.Diagnostics{}
	}

	access, diags := model.ParseAccess(ctx, cfg)
	if diags.HasError() {
		return nil, diags
	}

	return &opensearch.Access{
		DataTransfer: access.DataTransfer.ValueBool(),
		Serverless:   access.Serverless.ValueBool(),
	}, diag.Diagnostics{}
}

package mdb_clickhouse_cluster_v2

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/clickhouse/v1"
	clickhouseConfig "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/clickhouse/v1/config"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	provider_config "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/timestamp"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/clickhouse/framework/mdb_clickhouse_cluster_v2/models"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/clickhouse/framework/mdb_clickhouse_cluster_v2/utils"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/clickhouse/framework/mdb_clickhouse_cluster_v2/validators"
)

const (
	yandexMDBClickHouseClusterCreateTimeout  = 60 * time.Minute
	yandexMDBClickHouseClusterDeleteTimeout  = 30 * time.Minute
	yandexMDBClickHouseClusterUpdateTimeout  = 90 * time.Minute
	yandexMDBClickHouseClusterPollInterval   = 10 * time.Second
	yandexMDBClickHouseClusterRestoreTimeout = 48 * time.Hour
)

var (
	_ resource.ResourceWithModifyPlan     = &clusterResource{}
	_ resource.ResourceWithValidateConfig = &clusterResource{}
)

type clusterResource struct {
	providerConfig *provider_config.Config
}

func NewClickHouseClusterResourceV2() resource.Resource {
	return &clusterResource{}
}

func (r *clusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdb_clickhouse_cluster_v2"
}

func (r *clusterResource) Configure(_ context.Context,
	req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	providerConfig, ok := req.ProviderData.(*provider_config.Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *provider_config.Config, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.providerConfig = providerConfig
}

type externalReplicaKey struct {
	group string
	shard string
	host  string
}

type externalReplicaMap map[externalReplicaKey]models.ExternalShardReplica

func externalReplicasByIdentity(ctx context.Context, value types.List, passwords externalReplicaMap, diags *diag.Diagnostics) externalReplicaMap {
	result := externalReplicaMap{}
	if value.IsNull() || value.IsUnknown() {
		return result
	}
	var groups []models.ShardGroup
	diags.Append(value.ElementsAs(ctx, &groups, false)...)
	for _, group := range groups {
		if group.ExternalShards.IsNull() || group.ExternalShards.IsUnknown() {
			continue
		}
		var shards []models.ExternalShardModel
		diags.Append(group.ExternalShards.ElementsAs(ctx, &shards, false)...)
		for _, shard := range shards {
			if shard.Replica.IsNull() || shard.Replica.IsUnknown() {
				continue
			}
			var replicas []models.ExternalShardReplica
			diags.Append(shard.Replica.ElementsAs(ctx, &replicas, false)...)
			for _, replica := range replicas {
				key := externalReplicaKey{group.Name.ValueString(), shard.Name.ValueString(), replica.Host.ValueString()}
				if password, ok := passwords[key]; ok {
					replica.PasswordWo = password.PasswordWo
				}
				result[key] = replica
			}
		}
	}
	return result
}

func externalReplicaPassword(plan, state models.ExternalShardReplica, isNew bool, diags *diag.Diagnostics) (string, bool) {
	if !plan.PasswordWoVersion.IsNull() {
		if !isNew && plan.PasswordWoVersion.Equal(state.PasswordWoVersion) {
			return "", false
		}
		password := plan.PasswordWo
		if password.IsNull() || password.IsUnknown() {
			diags.AddError("Missing external replica password", fmt.Sprintf(
				"password_wo must be configured for external replica %q when it is created or password_wo_version changes.",
				plan.Host.ValueString(),
			))
			return "", false
		}
		return password.ValueString(), true
	}

	return plan.Password.ValueString(), isNew || !plan.Password.Equal(state.Password)
}

func clickHouseClusterAdminPasswordForCreate(plan *models.ClusterResource, passwordWo types.String) string {
	if !passwordWo.IsNull() && !passwordWo.IsUnknown() {
		return passwordWo.ValueString()
	}
	return plan.AdminPassword.ValueString()
}

func clickHouseClusterAdminPasswordChange(plan, state *models.ClusterResource, passwordWo types.String) (string, bool, diag.Diagnostics) {
	password := plan.AdminPassword.ValueString()
	passwordChanged := !plan.AdminPassword.IsNull() && !plan.AdminPassword.Equal(state.AdminPassword)

	if plan.AdminPasswordWoVersion.IsNull() || plan.AdminPasswordWoVersion.Equal(state.AdminPasswordWoVersion) {
		return password, passwordChanged, nil
	}
	if passwordWo.IsNull() || passwordWo.IsUnknown() {
		diagnostics := diag.Diagnostics{}
		diagnostics.AddAttributeError(
			path.Root("admin_password_wo"),
			"Missing ClickHouse admin password",
			"admin_password_wo must be configured when admin_password_wo_version changes",
		)
		return "", false, diagnostics
	}

	return passwordWo.ValueString(), true, nil
}

func (r *clusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Load the current state of the resource
	var state models.ClusterResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update Resource State
	prevState := state
	refreshState(ctx, &prevState, &state, r.providerConfig.SDKv2, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	d := resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(d...)
}

func (r *clusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var (
		plan                  models.ClusterResource
		existingFormatSchemas []*clickhouse.FormatSchema
		existingMlModels      []*clickhouse.MlModel
		existingShardGroups   []*clickhouse.ShardGroup
		existingExtensions    []*clickhouse.ClusterExtension
		existingDicts         []*clickhouseConfig.ClickhouseConfig_ExternalDictionary
	)

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	var passwordWo types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("admin_password_wo"), &passwordWo)...)
	var shardGroups types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("shard_group"), &shardGroups)...)
	shardGroupConfig := externalReplicasByIdentity(ctx, shardGroups, nil, &resp.Diagnostics)
	shardGroupPlan := externalReplicasByIdentity(ctx, plan.ShardGroup, shardGroupConfig, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	isRestore := !plan.Restore.IsNull() && !plan.Restore.IsUnknown()

	defaultCreateTimeout := yandexMDBClickHouseClusterCreateTimeout
	if isRestore {
		defaultCreateTimeout = yandexMDBClickHouseClusterRestoreTimeout
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, defaultCreateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	hostSpecsSlice, diags := mdbcommon.CreateClusterHosts(ctx, clickhouseHostService, plan.HostSpecs)

	// Create or restore cluster
	adminPassword := clickHouseClusterAdminPasswordForCreate(&plan, passwordWo)
	if isRestore {
		request, requestDiags := prepareRestoreRequest(
			ctx,
			&plan,
			adminPassword,
			&r.providerConfig.ProviderState,
			hostSpecsSlice,
		)
		resp.Diagnostics.Append(requestDiags...)
		if resp.Diagnostics.HasError() {
			return
		}

		r.createClusterFromBackup(ctx, request, &plan, &resp.Diagnostics)
	} else {
		request := prepareClusterCreateRequest(
			ctx,
			&plan,
			adminPassword,
			&r.providerConfig.ProviderState,
			&resp.Diagnostics,
			hostSpecsSlice,
		)
		if resp.Diagnostics.HasError() {
			return
		}

		r.createCluster(ctx, request, &plan, &resp.Diagnostics)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	if isRestore {
		cid := plan.Id.ValueString()
		existingFormatSchemas = clickhouseApi.ListFormatSchemas(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid)
		existingMlModels = clickhouseApi.ListMlModels(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid)
		existingShardGroups = clickhouseApi.ListShardGroups(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid)
		existingExtensions = clickhouseApi.ListExtensions(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid)
		existingDicts = clickhouseApi.ListExternalDictionaries(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Create format schemas
	r.createFormatSchemas(ctx, plan, existingFormatSchemas, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create ml models
	r.createMlModels(ctx, plan, existingMlModels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create shard groups
	r.createShardGroups(ctx, plan, shardGroupPlan, existingShardGroups, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create extensions
	r.createExtensions(ctx, plan, existingExtensions, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create external dictionaries
	r.createExternalDictionaries(ctx, plan, existingDicts, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update state
	prevState := plan
	refreshState(ctx, &prevState, &plan, r.providerConfig.SDKv2, &resp.Diagnostics)
	diags = resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *clusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan models.ClusterResource
	var state models.ClusterResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	var passwordWo types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("admin_password_wo"), &passwordWo)...)
	var shardGroups types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("shard_group"), &shardGroups)...)
	shardGroupConfig := externalReplicasByIdentity(ctx, shardGroups, nil, &resp.Diagnostics)
	shardGroupPlan := externalReplicasByIdentity(ctx, plan.ShardGroup, shardGroupConfig, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, diags := plan.Timeouts.Update(ctx, yandexMDBClickHouseClusterUpdateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	tflog.Debug(ctx, "Updating ClickHouse Cluster", map[string]any{"id": plan.Id.ValueString()})
	adminPassword, adminPasswordChanged, passwordDiags := clickHouseClusterAdminPasswordChange(&plan, &state, passwordWo)
	resp.Diagnostics.Append(passwordDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	migrateToKeeper := detectKeeperMigration(ctx, state.HostSpecs, plan.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if migrateToKeeper && (plan.AllowDegradationToReadOnly.IsNull() ||
		plan.AllowDegradationToReadOnly.IsUnknown() ||
		!plan.AllowDegradationToReadOnly.ValueBool()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("allow_degradation_to_read_only"),
			"Migration to Keeper requires read-only degradation allowance",
			"Set allow_degradation_to_read_only to true when changing coordinator hosts from ZOOKEEPER to KEEPER.",
		)
		return
	}

	planChHostSpecs, planKeeperHostSpecs := splitHostSpecsByType(ctx, plan.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	stateChHostSpecs, stateKeeperHostSpecs := splitHostSpecsByType(ctx, state.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if !state.FolderId.Equal(plan.FolderId) {
		// Update folder id
		tflog.Debug(ctx, "Updating ClickHouse folder id")
		updateFolderIdRequest := prepareFolderIdUpdateRequest(&state, &plan)

		clickhouseApi.MoveCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, updateFolderIdRequest)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !state.Version.Equal(plan.Version) {
		// Update ClickHouse version
		tflog.Debug(ctx, "Updating ClickHouse version")
		updateVersionRequest := prepareVersionUpdateRequest(&state, &plan)

		clickhouseApi.UpdateCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, updateVersionRequest)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Update cluster settings
	tflog.Debug(ctx, "Updating ClickHouse cluster settings")
	clusterSettingsPlan := plan
	if migrateToKeeper {
		// Coordinator resources are applied by MigrateToKeeper. Updating them here would resize
		// the old ZooKeeper hosts immediately before replacing them with Keeper hosts.
		clusterSettingsPlan.ZooKeeper = state.ZooKeeper
	}
	updateRequest := prepareClusterUpdateRequest(ctx, &state, &clusterSettingsPlan, adminPassword, adminPasswordChanged, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	clickhouseApi.UpdateCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, updateRequest)
	if resp.Diagnostics.HasError() {
		return
	}

	// Opts generate
	copySchema := true
	if !plan.CopySchemaOnNewHosts.IsNull() && !plan.CopySchemaOnNewHosts.IsUnknown() {
		copySchema = plan.CopySchemaOnNewHosts.ValueBool()
	}

	shardSpecs := models.ExpandListShard(ctx, plan.Shards, plan.Id.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	mapShardNameShardSpec := map[string]*clickhouse.ShardConfigSpec{}
	for _, shardSpec := range shardSpecs {
		configSpec := shardSpec.ConfigSpec
		if configSpec != nil {
			mapShardNameShardSpec[shardSpec.Name] = configSpec
		}
	}

	planZooKeeper := models.ExpandZooKeeper(ctx, plan.ZooKeeper, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	var planZooKeeperResources *clickhouse.Resources
	if planZooKeeper != nil {
		planZooKeeperResources = planZooKeeper.Resources
	}

	opts := ClickHouseOpts{
		HasCoordinator:           len(stateKeeperHostSpecs.Elements()) > 0,
		CoordinatorResources:     planZooKeeperResources,
		CopySchema:               copySchema,
		PlanShardSpecByShardName: mapShardNameShardSpec,
	}

	if migrateToKeeper {
		migrationRequest := prepareMigrateToKeeperRequest(
			ctx,
			plan.Id.ValueString(),
			planKeeperHostSpecs,
			planZooKeeperResources,
			plan.AllowDegradationToReadOnly.ValueBool(),
			&resp.Diagnostics,
		)
		if resp.Diagnostics.HasError() {
			return
		}

		clickhouseApi.MigrateToKeeper(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, migrationRequest)
	} else {
		// Migration creates Keeper hosts and removes ZooKeeper hosts atomically, so the generic
		// host reconciler must not manage coordinator hosts in the same apply.
		tflog.Debug(ctx, "Updating ZooKeeper/Keeper hosts")
		mdbcommon.UpdateClusterHosts(
			ctx,
			r.providerConfig.SDKv2,
			&resp.Diagnostics,
			clickhouseHostService,
			&clickhouseApi,
			plan.Id.ValueString(),
			opts,
			planKeeperHostSpecs,
			stateKeeperHostSpecs,
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	// Update ClickHouse hosts and shards
	tflog.Debug(ctx, "Updating ClickHouse hosts and shards")
	mdbcommon.UpdateClusterHostsWithShards(
		ctx,
		r.providerConfig.SDKv2,
		&resp.Diagnostics,
		clickhouseHostService,
		&clickhouseApi,
		plan.Id.ValueString(),
		opts,
		planChHostSpecs,
		stateChHostSpecs,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	if !state.Shards.Equal(plan.Shards) {
		// Update shards
		tflog.Debug(ctx, "Updating Clickhouse shards")
		updateShards(ctx, plan, r.providerConfig.SDKv2, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !state.FormatSchema.Equal(plan.FormatSchema) {
		// Update format schemas
		tflog.Debug(ctx, "Updating Clickhouse format schemas")
		updateFormatSchemas(ctx, plan, r.providerConfig.SDKv2, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !state.MLModel.Equal(plan.MLModel) {
		// Update ml models
		tflog.Debug(ctx, "Updating Clickhouse ml models")
		updateMlModels(ctx, plan, r.providerConfig.SDKv2, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !state.ShardGroup.Equal(plan.ShardGroup) {
		// Update shard groups
		tflog.Debug(ctx, "Updating Clickhouse shard groups")
		updateShardGroups(ctx, state, plan, shardGroupPlan, r.providerConfig.SDKv2, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !state.Extension.Equal(plan.Extension) {
		// Update extensions
		tflog.Debug(ctx, "Updating Clickhouse extensions")
		updateExtensions(ctx, plan, r.providerConfig.SDKv2, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !state.ExternalDictionary.Equal(plan.ExternalDictionary) {
		// Update external dictionaries
		tflog.Debug(ctx, "Updating Clickhouse external dictionaries")
		updateExternalDictionaries(ctx, state, plan, r.providerConfig.SDKv2, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Update state
	prevState := plan
	refreshState(ctx, &prevState, &plan, r.providerConfig.SDKv2, &resp.Diagnostics)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *clusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state models.ClusterResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, yandexMDBClickHouseClusterDeleteTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	cid := state.Id.ValueString()
	clickhouseApi.DeleteCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Plan modify logic:
// - add coordinator hosts without zookeeper.resources	  => zookeeper.resources 						  = Unknown
// - migrate ZooKeeper hosts to Keeper                    => hosts[*].fqdn                                = Unknown
// - clickhouse.<resources|disk_size_autoscaling> changed => shards[*].<resources|disk_size_autoscaling>  = Unknown
// - shards[*].<resources|disk_size_autoscaling> changed  => clickhouse.<resources|disk_size_autoscaling> = Unknown
// - version changed                                      => clickhouse.config.<absent in config>         = Unknown
func (r *clusterResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	maintenance.ModifyPlan[types.Object](ctx, req, resp)

	if req.Plan.Raw.IsNull() || req.Config.Raw.IsNull() {
		return
	}

	if req.State.Raw.IsNull() {
		var planHosts types.Map
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("hosts"), &planHosts)...)
		if resp.Diagnostics.HasError() {
			return
		}

		validateNewClusterCoordinator(ctx, planHosts, &resp.Diagnostics)
		return
	}

	var config, plan, state models.ClusterResource
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(resp.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	markClickHouseConfigUnknown(ctx, config, plan, state, resp)
	if resp.Diagnostics.HasError() {
		return
	}

	// zookeeper resources
	_, planKeeperHosts := splitHostSpecsByType(ctx, plan.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	_, stateKeeperHosts := splitHostSpecsByType(ctx, state.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	migrateToKeeper := detectKeeperMigration(ctx, state.HostSpecs, plan.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	validateAddedCoordinator(ctx, state.HostSpecs, plan.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if migrateToKeeper {
		if plan.AllowDegradationToReadOnly.IsNull() ||
			(!plan.AllowDegradationToReadOnly.IsUnknown() && !plan.AllowDegradationToReadOnly.ValueBool()) {
			resp.Diagnostics.AddAttributeError(
				path.Root("allow_degradation_to_read_only"),
				"Migration to Keeper requires read-only degradation allowance",
				"Set allow_degradation_to_read_only to true when changing coordinator hosts from ZOOKEEPER to KEEPER.",
			)
			return
		}

		planHosts := markKeeperFQDNsUnknown(ctx, plan.HostSpecs, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}

		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("hosts"), planHosts)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if len(planKeeperHosts.Elements()) > 0 && len(stateKeeperHosts.Elements()) == 0 {
		configResources, hasResources := config.ZooKeeper.Attributes()["resources"]
		if !hasResources || configResources.IsNull() {
			resp.Diagnostics.Append(
				resp.Plan.SetAttribute(
					ctx,
					path.Root("zookeeper").AtName("resources"),
					types.ObjectUnknown(models.ResourcesAttrTypes),
				)...,
			)
			if resp.Diagnostics.HasError() {
				return
			}
		}
	}

	// resources
	resourcesAttrName := "resources"
	configCHRes, configCHResSet := models.GetClickHouseResources(ctx, config, &resp.Diagnostics)
	configShardsRes, configShardsResSet := getShardOverrides(ctx, config, &resp.Diagnostics, models.ShardResourcesGetter)

	// disk_size_autoscaling
	diskSizeAutoscalingAttrName := "disk_size_autoscaling"
	configCHDsa, configCHDsaSet := models.GetClickHouseDiskSizeAutoscaling(ctx, config, &resp.Diagnostics)
	configShardsDsa, configShardsDsaSet := getShardOverrides(ctx, config, &resp.Diagnostics, models.ShardDiskSizeAutoscalingGetter)

	if resp.Diagnostics.HasError() {
		return
	}

	// clickhouse subcluster change resources management mode
	if configCHResSet {
		stateCHRes, stateCHResSet := models.GetClickHouseResources(ctx, state, &resp.Diagnostics)
		if resp.Diagnostics.HasError() || !stateCHResSet {
			return
		}

		if !configCHRes.Equal(stateCHRes) {
			setShardsAttrUnknown(ctx, &plan, resourcesAttrName, models.ResourcesAttrTypes, resp)
		}
	}

	// clickhouse subcluster change disk size autoscaling settings management mode
	if configCHDsaSet {
		stateCHDsa, stateCHDsaSet := models.GetClickHouseDiskSizeAutoscaling(ctx, state, &resp.Diagnostics)
		if resp.Diagnostics.HasError() || !stateCHDsaSet {
			return
		}

		if !configCHDsa.Equal(stateCHDsa) {
			setShardsAttrUnknown(ctx, &plan, diskSizeAutoscalingAttrName, models.DiskSizeAutoscalingAttrTypes, resp)
		}
	}

	if resp.Diagnostics.HasError() {
		return
	}

	// shards change resources management mode
	if configShardsResSet {
		if shardOverridesChanged(ctx, configShardsRes, state, &resp.Diagnostics, models.ShardResourcesGetter) {
			resp.Diagnostics.Append(
				resp.Plan.SetAttribute(
					ctx,
					path.Root("clickhouse").AtName(resourcesAttrName),
					types.ObjectUnknown(models.ResourcesAttrTypes),
				)...,
			)
		}
	}

	// shards change disk size autoscaling settings management mode
	if configShardsDsaSet {
		if shardOverridesChanged(ctx, configShardsDsa, state, &resp.Diagnostics, models.ShardDiskSizeAutoscalingGetter) {
			resp.Diagnostics.Append(
				resp.Plan.SetAttribute(
					ctx,
					path.Root("clickhouse").AtName(diskSizeAutoscalingAttrName),
					types.ObjectUnknown(models.DiskSizeAutoscalingAttrTypes),
				)...,
			)
		}
	}
}

func (r *clusterResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		validators.ClickhouseShardConflictValidator{AttrName: "resources"},
		validators.ClickhouseShardConflictValidator{AttrName: "disk_size_autoscaling"},
		validators.ShardsHostsConsistencyValidator{},
	}
}

func (r *clusterResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	maintenance.ValidateConfig[types.Object](ctx, req, resp)

	mdbcommon.ValidateClusterConnectionManagerFromConfig(ctx, req.Config, path.Root("connection_manager"), &resp.Diagnostics)
}

func (r *clusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func refreshState(ctx context.Context, prevState, state *models.ClusterResource, sdk *ycsdk.SDK, diags *diag.Diagnostics) {
	cid := state.Id.ValueString()
	cluster := clickhouseApi.GetCluster(ctx, sdk, diags, cid)
	if diags.HasError() {
		return
	}

	entityIdToApiHosts := mdbcommon.ReadHosts(ctx, sdk, diags, clickhouseHostService, &clickhouseApi, state.HostSpecs, cid)
	if diags.HasError() {
		return
	}

	var d diag.Diagnostics
	state.HostSpecs, d = types.MapValueFrom(ctx, models.HostType, entityIdToApiHosts)
	diags.Append(d...)
	if diags.HasError() {
		return
	}

	state.Id = types.StringValue(cluster.Id)
	state.ClusterId = state.Id
	state.FolderId = types.StringValue(cluster.FolderId)
	state.CreatedAt = types.StringValue(timestamp.Get(cluster.GetCreatedAt()))
	state.Name = types.StringValue(cluster.Name)
	state.Description = types.StringValue(cluster.Description)
	state.Labels = mdbcommon.FlattenMapString(ctx, cluster.Labels, diags)
	state.Environment = types.StringValue(cluster.Environment.String())
	state.NetworkId = types.StringValue(cluster.NetworkId)

	saId := cluster.GetServiceAccountId()
	if saId == "" {
		state.ServiceAccountId = types.StringNull()
	} else {
		state.ServiceAccountId = types.StringValue(saId)
	}

	state.DeletionProtection = types.BoolValue(cluster.GetDeletionProtection())
	if windows := cluster.GetMaintenanceWindows(); windows != nil {
		state.MaintenanceWindows, state.MaintenanceWindow = maintenance.Flatten(ctx, state.MaintenanceWindows, windows, false, diags)
	} else {
		state.MaintenanceWindows = types.ObjectNull(maintenance.AttrTypes)
		state.MaintenanceWindow = mdbcommon.FlattenMaintenanceWindow[
			clickhouse.MaintenanceWindow,
			clickhouse.WeeklyMaintenanceWindow,
			clickhouse.AnytimeMaintenanceWindow,
			clickhouse.WeeklyMaintenanceWindow_WeekDay,
		](ctx, cluster.MaintenanceWindow, diags)
	}
	newSecurityGroupIds := mdbcommon.FlattenSetString(ctx, cluster.SecurityGroupIds, diags)
	if !utils.SetsAreEqual(state.SecurityGroupIds, newSecurityGroupIds) {
		state.SecurityGroupIds = newSecurityGroupIds
	}
	state.DiskEncryptionKeyId = mdbcommon.FlattenStringWrapper(ctx, cluster.DiskEncryptionKeyId, diags)

	state.Version = types.StringValue(cluster.Config.Version)
	state.ClickHouse = models.FlattenClickHouse(ctx, prevState.ClickHouse, cluster.Config.Clickhouse, diags)
	state.ZooKeeper = models.FlattenZooKeeper(ctx, cluster.Config.Zookeeper, diags)
	state.BackupWindowStart = mdbcommon.FlattenBackupWindowStart(ctx, cluster.Config.BackupWindowStart, diags)
	state.Access = models.FlattenAccess(ctx, cluster.Config.Access, diags)
	state.CloudStorage = models.FlattenCloudStorage(ctx, cluster.Config.CloudStorage, diags)
	state.AdminPassword = prevState.AdminPassword
	state.AdminPasswordWo = types.StringNull()
	state.AdminPasswordWoVersion = prevState.AdminPasswordWoVersion
	state.ConnectionManager = mdbcommon.FlattenClusterConnectionManagerFramework(ctx, cluster.Config.GetConnectionManager(), diags)
	state.SqlDatabaseManagement = mdbcommon.FlattenBoolWrapper(ctx, cluster.Config.SqlDatabaseManagement, diags)
	state.SqlUserManagement = mdbcommon.FlattenBoolWrapper(ctx, cluster.Config.SqlUserManagement, diags)
	state.EmbeddedKeeper = mdbcommon.FlattenBoolWrapper(ctx, cluster.Config.EmbeddedKeeper, diags)
	state.BackupRetainPeriodDays = mdbcommon.FlattenInt64Wrapper(ctx, cluster.Config.BackupRetainPeriodDays, diags)
	state.PerformanceDiagnostics = models.FlattenPerformanceDiagnostics(ctx, cluster.Config.PerformanceDiagnostics, diags)
	state.Monitoring = models.FlattenListMonitoring(ctx, cluster.Monitoring, diags)
	state.FullVersion = types.StringValue(cluster.Config.FullVersion)

	currentFormatSchemas := clickhouseApi.ListFormatSchemas(ctx, sdk, diags, cid)
	state.FormatSchema = models.FlattenListFormatSchema(ctx, currentFormatSchemas, diags)

	currentMlModels := clickhouseApi.ListMlModels(ctx, sdk, diags, cid)
	state.MLModel = models.FlattenListMLModel(ctx, currentMlModels, diags)

	currentShards := clickhouseApi.ListShards(ctx, sdk, diags, cid)
	state.Shards = models.FlattenListShard(ctx, currentShards, diags)

	currentShardGroups := clickhouseApi.ListShardGroups(ctx, sdk, diags, cid)
	state.ShardGroup = models.FlattenListShardGroup(ctx, currentShardGroups, prevState.ShardGroup, diags)

	currentExtensions := clickhouseApi.ListExtensions(ctx, sdk, diags, cid)
	state.Extension = models.FlattenListExtensions(ctx, currentExtensions, diags)

	currentDicts := clickhouseApi.ListExternalDictionaries(ctx, sdk, diags, cid)
	state.ExternalDictionary = models.FlattenExternalDictionaries(ctx, currentDicts, prevState.ExternalDictionary, diags)
}

func markClickHouseConfigUnknown(
	ctx context.Context,
	config, plan, state models.ClusterResource,
	resp *resource.ModifyPlanResponse,
) {
	if config.Version.IsNull() || config.Version.IsUnknown() || config.Version.Equal(state.Version) {
		return
	}

	planConfig := clickHouseConfigObject(ctx, plan.ClickHouse, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || planConfig.IsNull() || planConfig.IsUnknown() {
		return
	}

	newPlanConfig := unsetAttributesUnknown(
		ctx, planConfig, clickHouseConfigObject(ctx, config.ClickHouse, &resp.Diagnostics), &resp.Diagnostics,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(
		resp.Plan.SetAttribute(ctx, path.Root("clickhouse").AtName("config"), newPlanConfig)...,
	)
}

func clickHouseConfigObject(ctx context.Context, clickHouse types.Object, diags *diag.Diagnostics) types.Object {
	nullConfig := types.ObjectNull(models.ClickhouseConfigAttrTypes)
	if clickHouse.IsNull() || clickHouse.IsUnknown() {
		return nullConfig
	}

	config, ok := clickHouse.Attributes()["config"].(types.Object)
	if !ok {
		diags.AddError(
			"Failed to read ClickHouse config",
			"Expected clickhouse.config to be an object. Please report this issue to the provider developers.",
		)
		return nullConfig
	}

	return config
}

// unsetAttributesUnknown returns the plan object with every attribute that is not set in the
// configuration replaced by an unknown value of the same type, descending into nested objects.
func unsetAttributesUnknown(ctx context.Context, plan, config types.Object, diags *diag.Diagnostics) types.Object {
	attrTypes := plan.AttributeTypes(ctx)
	if config.IsNull() || config.IsUnknown() {
		return types.ObjectUnknown(attrTypes)
	}

	planAttrs := maps.Clone(plan.Attributes())
	configAttrs := config.Attributes()
	for name, planValue := range planAttrs {
		configValue, ok := configAttrs[name]
		if ok && !configValue.IsNull() {
			planObject, isObject := planValue.(types.Object)
			if isObject && !planObject.IsNull() && !planObject.IsUnknown() {
				configObject, _ := configValue.(types.Object)
				planAttrs[name] = unsetAttributesUnknown(ctx, planObject, configObject, diags)
			}
			continue
		}

		unknownValue, err := attrTypes[name].ValueFromTerraform(
			ctx, tftypes.NewValue(attrTypes[name].TerraformType(ctx), tftypes.UnknownValue),
		)
		if err != nil {
			diags.AddError(
				"Failed to build unknown value for "+name,
				err.Error()+". Please report this issue to the provider developers.",
			)
			return plan
		}
		planAttrs[name] = unknownValue
	}

	newPlan, d := types.ObjectValue(attrTypes, planAttrs)
	diags.Append(d...)
	if d.HasError() {
		return plan
	}

	return newPlan
}

func shardOverridesChanged(
	ctx context.Context,
	configOverrides map[string]types.Object,
	state models.ClusterResource,
	diags *diag.Diagnostics,
	getter func(models.Shard) types.Object,
) bool {
	if state.Shards.IsNull() || state.Shards.IsUnknown() {
		return true
	}

	stateShards := map[string]models.Shard{}
	diags.Append(state.Shards.ElementsAs(ctx, &stateShards, false)...)
	if diags.HasError() {
		return true
	}

	for shardName, configObject := range configOverrides {
		st, ok := stateShards[shardName]
		if !ok {
			return true
		}
		currentObject := getter(st)
		if currentObject.IsNull() || currentObject.IsUnknown() || !configObject.Equal(currentObject) {
			return true
		}
	}

	return false
}

func setShardsAttrUnknown(
	ctx context.Context,
	plan *models.ClusterResource,
	attrName string,
	attrTypes map[string]attr.Type,
	resp *resource.ModifyPlanResponse,
) {
	if plan.Shards.IsNull() || plan.Shards.IsUnknown() {
		return
	}

	planShards := map[string]types.Object{}
	resp.Diagnostics.Append(plan.Shards.ElementsAs(ctx, &planShards, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for shardName := range planShards {
		resp.Diagnostics.Append(
			resp.Plan.SetAttribute(
				ctx,
				path.Root("shards").AtMapKey(shardName).AtName(attrName),
				types.ObjectUnknown(attrTypes),
			)...,
		)
		if resp.Diagnostics.HasError() {
			return
		}
	}
}

func getShardOverrides(
	ctx context.Context,
	cluster models.ClusterResource,
	diags *diag.Diagnostics,
	getter func(models.Shard) types.Object,
) (map[string]types.Object, bool) {
	if cluster.Shards.IsNull() || cluster.Shards.IsUnknown() {
		return nil, false
	}

	shards := map[string]models.Shard{}
	diags.Append(cluster.Shards.ElementsAs(ctx, &shards, false)...)
	if diags.HasError() {
		return nil, false
	}

	overrides := make(map[string]types.Object)
	for name, s := range shards {
		v := getter(s)
		if v.IsNull() || v.IsUnknown() {
			continue
		}
		overrides[name] = v
	}

	return overrides, len(overrides) > 0
}

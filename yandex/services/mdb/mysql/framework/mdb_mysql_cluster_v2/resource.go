package mdb_mysql_cluster_v2

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/mysql/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	"github.com/yandex-cloud/terraform-provider-yandex/common/defaultschema"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon"
	vpcschema "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/vpc/framework/defaultschema"

	provider_config "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"

	utils "github.com/yandex-cloud/terraform-provider-yandex/pkg/wrappers"

	mysqlcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/mysql/common"
)

const (
	yandexMDBMySQLClusterDefaultTimeout = 30 * time.Minute
	yandexMDBMySQLClusterUpdateTimeout  = 60 * time.Minute
)

type clusterResource struct {
	providerConfig *provider_config.Config
}

var _ resource.ResourceWithValidateConfig = (*clusterResource)(nil)

func NewMySQLClusterResourceV2() resource.Resource {
	return &clusterResource{}
}

func (r *clusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	// TODO we are open for better ideas
	resp.TypeName = req.ProviderTypeName + "_mdb_mysql_cluster_v2"
}

func (r *clusterResource) Configure(_ context.Context,
	req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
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

func (r *clusterResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a MySQL cluster within the Yandex Cloud. For more information, see [the official documentation](https://cloud.yandex.com/docs/managed-mysql/). [How to connect to the DB](https://yandex.cloud/docs/managed-mysql/quickstart#connect). To connect, use port 6432. The port number is not configurable.",
		Attributes: map[string]schema.Attribute{
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Update: true,
				Delete: true,
			}),
			"id": schema.StringAttribute{
				Description: common.ResourceDescriptions["id"],
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name of the MySQL cluster. Provided by the client when the cluster is created.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Description of the MySQL cluster.",
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Optional:    true,
			},
			"folder_id":  defaultschema.FolderId(),
			"network_id": vpcschema.NetworkId(),
			"environment": schema.StringAttribute{
				Description: "Deployment environment of the MySQL cluster.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"labels": defaultschema.Labels(),
			"hosts": schema.MapNestedAttribute{
				Description: "A host configuration of the MySQL cluster.",
				Required:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"zone": schema.StringAttribute{
							Description: "The availability zone where the host is located.",
							Required:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"subnet_id": schema.StringAttribute{
							Description: "ID of the subnet where the host is located.",
							Optional:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"assign_public_ip": schema.BoolAttribute{
							Description: "Assign a public IP address to the host.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
						"fqdn": schema.StringAttribute{
							Description: "The fully qualified domain name of the host.",
							Computed:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"replication_source": schema.StringAttribute{
							Description: "FQDN of the host that is used as a replication source. Resolved from replication_source_name.",
							Computed:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"replication_source_name": schema.StringAttribute{
							Description: "Label (map key) of the host to use as replication source. Use this during cluster creation when FQDNs are not yet known.",
							Optional:    true,
						},
					},
				},
			},
			"deletion_protection": defaultschema.DeletionProtection(),
			"version": schema.StringAttribute{
				Description: "Version of the MySQL cluster.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"5.7",
						"8.0",
						"8.4",
						"9.7",
					),
				},
			},
			"access": schema.SingleNestedAttribute{
				Description: "Access policy to the MySQL cluster.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"data_lens": schema.BoolAttribute{
						Description: "Allow access for Yandex DataLens.",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
					"web_sql": schema.BoolAttribute{
						Description: "Allow access for SQL queries in the management console",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
					"data_transfer": schema.BoolAttribute{
						Description: "Allow access for DataTransfer",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
					"yandex_query": schema.BoolAttribute{
						Description: "Allow access for YandexQuery",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
				},
			},
			"performance_diagnostics": schema.SingleNestedAttribute{
				Description: "Cluster performance diagnostics settings. The structure is documented below.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Description: "Enable performance diagnostics",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
					"sessions_sampling_interval": schema.Int64Attribute{
						Description: "Interval (in seconds) for pg_stat_activity sampling Acceptable values are 1 to 86400, inclusive.",
						Required:    true,
						Validators: []validator.Int64{
							int64validator.Between(1, 86400),
						},
					},
					"statements_sampling_interval": schema.Int64Attribute{
						Description: "Interval (in seconds) for pg_stat_statements sampling Acceptable values are 60 to 86400, inclusive.",
						Required:    true,
						Validators: []validator.Int64{
							int64validator.Between(60, 86400),
						},
					},
				},
			},
			"disk_size_autoscaling": schema.SingleNestedAttribute{
				Description: "Cluster disk size autoscaling settings.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"disk_size_limit": schema.Int64Attribute{
						Description: "The overall maximum for disk size (GB) that limits all autoscaling iterations.",
						Required:    true,
						Validators: []validator.Int64{
							mdbcommon.Int64GreaterValidator(path.MatchRoot("resources").AtName("disk_size")),
						},
					},
					"planned_usage_threshold": schema.Int64Attribute{
						Description: "Maintenance window autoscaling disk usage (percent).",
						Computed:    true,
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.Any(
								int64validator.OneOf(0),
								maintenance.WeeklyScheduleValidator(),
								int64validator.AlsoRequires(
									path.MatchRoot("maintenance_window"),
									path.MatchRoot("maintenance_window").AtName("type"),
									path.MatchRoot("maintenance_window").AtName("hour"),
									path.MatchRoot("maintenance_window").AtName("day"),
								),
							),
						},
						Default: int64default.StaticInt64(0),
					},
					"emergency_usage_threshold": schema.Int64Attribute{
						Description: "Immediate autoscaling disk usage (percent).",
						Computed:    true,
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.Any(
								mdbcommon.Int64GreaterValidator(path.MatchRoot("disk_size_autoscaling").AtName("planned_usage_threshold")),
								int64validator.OneOf(0),
							),
						},
						Default: int64default.StaticInt64(0),
					},
				},
			},
			"backup_retain_period_days": schema.Int64Attribute{
				Description: "The period in days during which backups are stored.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(7),
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"backup_window_start": schema.SingleNestedAttribute{
				Description: "Time to start the daily backup, in the UTC timezone.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"hours": schema.Int64Attribute{
						Description: "The hour at which backup will be started (UTC).",
						Computed:    true,
						Optional:    true,
						Default:     int64default.StaticInt64(0),
						Validators: []validator.Int64{
							int64validator.Between(0, 23),
						},
					},
					"minutes": schema.Int64Attribute{
						Description: "The minute at which backup will be started (UTC).",
						Computed:    true,
						Optional:    true,
						Default:     int64default.StaticInt64(0),
						Validators: []validator.Int64{
							int64validator.Between(0, 59),
						},
					},
				},
			},
			"connection_manager": mdbcommon.ClusterConnectionManagerFrameworkSchema(),
			"restore": schema.SingleNestedAttribute{
				Description: "The cluster will be created from the specified backup or source cluster.",
				Optional:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
				Attributes: map[string]schema.Attribute{
					"backup_id": schema.StringAttribute{
						Description: "Backup ID. The cluster will be created from the specified backup. [How to get a list of MySQL backups](https://yandex.cloud/docs/managed-mysql/operations/cluster-backups). Should not be used together with `source_cluster_id`.",
						Optional:    true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
							stringvalidator.ExactlyOneOf(
								path.MatchRelative(),
								path.MatchRelative().AtParent().AtName("source_cluster_id"),
							),
						},
					},
					"time": schema.StringAttribute{
						Description: "Timestamp of the moment to which the MySQL cluster should be restored. (Format: `2006-01-02T15:04:05` - UTC). Required when `source_cluster_id` is used.",
						Optional:    true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
						Validators: []validator.String{
							mdbcommon.NewStringToTimeValidator(),
						},
					},
					"source_cluster_id": schema.StringAttribute{
						Description: "ID of the source cluster to restore from. The latest backup suitable for `time` will be used for the restore. `time` is required. Should not be used together with `backup_id`.",
						Optional:    true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
							stringvalidator.ExactlyOneOf(
								path.MatchRelative(),
								path.MatchRelative().AtParent().AtName("backup_id"),
							),
							stringvalidator.AlsoRequires(
								path.MatchRelative().AtParent().AtName("time"),
							),
						},
					},
				},
			},
			"mysql_config": schema.MapAttribute{
				CustomType:  mdbcommon.NewSettingsMapType(msAttrProvider),
				Optional:    true,
				Computed:    true,
				Description: "MySQL cluster configuration. For detailed information specific to your MySQL version, please refer to the [API proto specifications](https://github.com/yandex-cloud/cloudapi/tree/master/yandex/cloud/mdb/mysql/v1/config).",
				PlanModifiers: []planmodifier.Map{
					mysqlConfigStateForUnknown{},
				},
			},
			"disk_encryption_key_id": schema.StringAttribute{
				Description: "ID of the symmetric encryption key used to encrypt the disk of the cluster.",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"security_group_ids": vpcschema.SecurityGroupIds(),
			// Optional nested attribute maintenance_window required all optional nested attributes
			// But if the block is specified explicitly, then the type attribute is required
			"maintenance_windows": maintenance.Schema(),
			"maintenance_window": schema.SingleNestedAttribute{
				Description: "Maintenance policy of the MySQL cluster.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Object{
					NewMaintenanceWindowStructValidator(),
				},
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Description: "Type of maintenance window. Can be either ANYTIME or WEEKLY. A day and hour of window need to be specified with weekly window.",
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("ANYTIME", "WEEKLY"),
						},
					},
					"day": schema.StringAttribute{
						Description: "Day of the week (in DDD format). Allowed values: \"MON\", \"TUE\", \"WED\", \"THU\", \"FRI\", \"SAT\",\"SUN\"",
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf(
								"MON", "TUE",
								"WED", "THU",
								"FRI", "SAT",
								"SUN",
							),
						},
					},
					"hour": schema.Int64Attribute{
						Description: "Hour of the day in UTC (in HH format). Allowed value is between 1 and 24.",
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.Between(1, 24),
						},
					},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"resources": schema.SingleNestedBlock{
				Description: "Resources allocated to hosts of the MySQL cluster.",
				Attributes: map[string]schema.Attribute{
					"resource_preset_id": schema.StringAttribute{
						Description: "ID of the resource preset that determines the number of CPU cores and memory size for the host.",
						Required:    true,
					},
					"disk_type_id": schema.StringAttribute{
						Description: "ID of the disk type that determines the disk performance characteristics.",
						Required:    true,
					},
					"disk_size": schema.Int64Attribute{
						Description: "Size of the disk in bytes.",
						Required:    true,
					},
				},
			},
		},
	}
}

func (r *clusterResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	maintenance.ValidateConfig[types.Object](ctx, req, resp)

	mdbcommon.ValidateClusterConnectionManagerFromConfig(ctx, req.Config, path.Root("connection_manager"), &resp.Diagnostics)
}

func (r *clusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Load the current state of the resource
	var state Cluster
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update Resource State
	r.refreshResourceState(ctx, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	d := resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(d...)
}

func (r *clusterResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	maintenance.ModifyPlan[types.Object](ctx, req, resp)

	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var plan Cluster
	var state Cluster
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(resp.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Modifying plan for cluster", map[string]interface{}{"id": plan.Id.ValueString()})

	autoscalingOn := utils.IsPresent(attr.Value(state.DiskSizeAutoscaling))

	// remove changes on disk_size from plan if enabled autoscaling
	plan.Resources = mdbcommon.FixDiskSizeOnAutoscalingChanges(ctx, plan.Resources, state.Resources, autoscalingOn, &resp.Diagnostics)

	// When replication_source_name changes, mark replication_source as unknown so
	// Terraform shows "(known after apply)" instead of the stale FQDN from state.
	var planHostsMap map[string]Host
	var stateHostsMap map[string]Host
	resp.Diagnostics.Append(plan.HostSpecs.ElementsAs(ctx, &planHostsMap, false)...)
	resp.Diagnostics.Append(state.HostSpecs.ElementsAs(ctx, &stateHostsMap, false)...)
	if !resp.Diagnostics.HasError() {
		rsChanged := false
		for label, planHost := range planHostsMap {
			stateHost, exists := stateHostsMap[label]
			if !exists || !planHost.ReplicationSourceName.Equal(stateHost.ReplicationSourceName) {
				planHost.ReplicationSource = types.StringUnknown()
				planHostsMap[label] = planHost
				rsChanged = true
			}
		}
		if rsChanged {
			var d diag.Diagnostics
			plan.HostSpecs, d = types.MapValueFrom(ctx, hostType, planHostsMap)
			resp.Diagnostics.Append(d...)
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.Plan.Set(ctx, plan)...)
}

// resolveReplicationSourceNames populates ReplicationSource (FQDN) from ReplicationSourceName (label)
// using the label->FQDN mapping from stateHostSpecs. This resolved copy is passed to the API;
// the original ReplicationSourceName values are preserved in state by refreshResourceState.
func resolveReplicationSourceNames(ctx context.Context, planHostSpecs types.Map, stateHostSpecs types.Map, diags *diag.Diagnostics) types.Map {
	stateHostsMap := make(map[string]Host)
	diags.Append(stateHostSpecs.ElementsAs(ctx, &stateHostsMap, false)...)
	if diags.HasError() {
		return planHostSpecs
	}

	labelToFQDN := make(map[string]string)
	for label, host := range stateHostsMap {
		if fqdn := host.FQDN.ValueString(); fqdn != "" {
			labelToFQDN[label] = fqdn
		}
	}

	planHostsMap := make(map[string]Host)
	diags.Append(planHostSpecs.ElementsAs(ctx, &planHostsMap, false)...)
	if diags.HasError() {
		return planHostSpecs
	}

	changed := false
	for label, host := range planHostsMap {
		rsName := host.ReplicationSourceName.ValueString()
		if rsName == "" {
			if stateHost, ok := stateHostsMap[label]; ok && stateHost.ReplicationSourceName.ValueString() != "" {
				host.ReplicationSource = types.StringValue("")
				planHostsMap[label] = host
				changed = true
			}
			continue
		}
		fqdn, ok := labelToFQDN[rsName]
		if !ok {
			diags.AddError(
				"Invalid replication_source_name",
				fmt.Sprintf("Host %q has replication_source_name %q which does not match any host label in the hosts map.", label, rsName),
			)
			continue
		}
		host.ReplicationSource = types.StringValue(fqdn)
		planHostsMap[label] = host
		changed = true
	}
	if diags.HasError() {
		return planHostSpecs
	}

	if !changed {
		return planHostSpecs
	}

	result, d := types.MapValueFrom(ctx, hostType, planHostsMap)
	diags.Append(d...)
	return result
}

func (r *clusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan Cluster
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, yandexMDBMySQLClusterDefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	tflog.Debug(ctx, "Creating MySQL Cluster")

	hostSpecsSlice, diags := mdbcommon.CreateClusterHosts(ctx, mysqlHostService, plan.HostSpecs)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	if utils.IsPresent(plan.Restore) {
		r.restoreCluster(ctx, diags, plan, hostSpecsSlice, resp)
	} else {
		r.createCluster(ctx, plan, hostSpecsSlice, resp)
	}
}

func (r *clusterResource) createCluster(
	ctx context.Context,
	plan Cluster,
	hostSpecsSlice []*mysql.HostSpec,
	resp *resource.CreateResponse,
) {
	// It is not possible to specify replication-source during cluster creation (host names are unknown)
	// so, create all hosts as HA-hosts, and then reconfigure it
	for _, spec := range hostSpecsSlice {
		spec.ReplicationSource = ""
	}

	request, diags := prepareCreateRequest(ctx, &plan, &r.providerConfig.ProviderState, hostSpecsSlice)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	cid := mysqlApi.CreateCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, request)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.Id = types.StringValue(cid)

	originalHostSpecs := plan.HostSpecs

	r.refreshResourceState(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update hosts after creation (e.g. configure cascade replicas).
	// Resolve replication_source_name labels to FQDNs (now known after first refresh).
	tflog.Info(ctx, "Updating cluster hosts after creation (if needed)...")
	resolvedHostSpecs := resolveReplicationSourceNames(ctx, originalHostSpecs, plan.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	mdbcommon.UpdateClusterHosts(
		ctx,
		r.providerConfig.SDKv2,
		&resp.Diagnostics,
		mysqlHostService,
		&mysqlApi,
		cid,
		struct{}{},
		resolvedHostSpecs,
		plan.HostSpecs,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshResourceState(ctx, &plan, &resp.Diagnostics)
	diags = resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *clusterResource) restoreCluster(
	ctx context.Context,
	diags diag.Diagnostics,
	plan Cluster,
	hostSpecsSlice []*mysql.HostSpec,
	resp *resource.CreateResponse,
) {
	request, diags := prepareRestoreRequest(ctx, &plan, &r.providerConfig.ProviderState, hostSpecsSlice)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	cid := mysqlApi.RestoreCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, request)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Id = types.StringValue(cid)

	r.refreshResourceState(ctx, &plan, &resp.Diagnostics)
	diags = resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *clusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Load the current plan
	// We shouldnt read the state because we shouldn't use the state in the host update method
	// The plan and the Api response should be enough
	var plan Cluster
	var state Cluster
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, diags := plan.Timeouts.Update(ctx, yandexMDBMySQLClusterUpdateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	tflog.Debug(ctx, "Updating MySQL Cluster", map[string]any{"id": plan.Id.ValueString()})
	tflog.Debug(ctx, fmt.Sprintf("Update MySQL Cluster state: %+v", state))
	tflog.Debug(ctx, fmt.Sprintf("Update MySQL Cluster plan: %+v", plan))

	updateVersionRequest, d := prepareVersionUpdateRequest(&state, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate settings for the target version before starting an irreversible upgrade.
	updateRequest, d := prepareUpdateRequest(ctx, &state, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	if updateVersionRequest != nil && len(updateVersionRequest.UpdateMask.GetPaths()) > 0 {
		mysqlApi.UpdateCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, updateVersionRequest)
		if resp.Diagnostics.HasError() {
			return
		}
		if updateRequest != nil && len(updateRequest.UpdateMask.GetPaths()) > 0 {
			cluster := mysqlApi.GetCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, plan.Id.ValueString())
			if resp.Diagnostics.HasError() {
				return
			}
			if err := mysqlcommon.RemoveUnchangedSettings(updateRequest, cluster.GetConfig()); err != nil {
				resp.Diagnostics.AddError("Failed to compare settings after MySQL upgrade", err.Error())
				return
			}
		}
	}

	if updateRequest != nil && len(updateRequest.UpdateMask.GetPaths()) > 0 {
		mysqlApi.UpdateCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, updateRequest)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Resolve replication_source_name labels to FQDNs before updating hosts.
	resolvedPlanHostSpecs := resolveReplicationSourceNames(ctx, plan.HostSpecs, state.HostSpecs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	mdbcommon.UpdateClusterHosts(
		ctx,
		r.providerConfig.SDKv2,
		&resp.Diagnostics,
		mysqlHostService,
		&mysqlApi,
		plan.Id.ValueString(),
		struct{}{},
		resolvedPlanHostSpecs,
		state.HostSpecs,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshResourceState(ctx, &plan, &resp.Diagnostics)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *clusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state Cluster
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, yandexMDBMySQLClusterDefaultTimeout)
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	cid := state.Id.ValueString()
	mysqlApi.DeleteCluster(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid)
}

func (r *clusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *clusterResource) refreshResourceState(ctx context.Context, state *Cluster, respDiagnostics *diag.Diagnostics) {
	cid := state.Id.ValueString()
	cluster := mysqlApi.GetCluster(ctx, r.providerConfig.SDKv2, respDiagnostics, cid)
	if respDiagnostics.HasError() {
		return
	}

	entityIdToApiHosts := mdbcommon.ReadHosts(ctx, r.providerConfig.SDKv2, respDiagnostics, mysqlHostService, &mysqlApi, state.HostSpecs, cid)

	// replication_source_name is user-configured and not returned by the API.
	// Preserve it from the incoming state so it survives refreshes.
	var prevHostsMap map[string]Host
	if !state.HostSpecs.IsNull() && !state.HostSpecs.IsUnknown() {
		d := state.HostSpecs.ElementsAs(ctx, &prevHostsMap, false)
		respDiagnostics.Append(d...)
		if !respDiagnostics.HasError() {
			for label, apiHost := range entityIdToApiHosts {
				if prev, ok := prevHostsMap[label]; ok {
					apiHost.ReplicationSourceName = prev.ReplicationSourceName
					entityIdToApiHosts[label] = apiHost
				}
			}
		}
	}

	var diags diag.Diagnostics
	state.HostSpecs, diags = types.MapValueFrom(ctx, hostType, entityIdToApiHosts)
	respDiagnostics.Append(diags...)
	if respDiagnostics.HasError() {
		return
	}

	state.Id = types.StringValue(cluster.Id)
	state.FolderId = types.StringValue(cluster.FolderId)
	state.NetworkId = types.StringValue(cluster.NetworkId)
	state.Name = types.StringValue(cluster.Name)
	state.Description = types.StringValue(cluster.Description)
	state.Environment = types.StringValue(cluster.Environment.String())
	state.Labels = mdbcommon.FlattenMapString(ctx, cluster.Labels, respDiagnostics)
	state.DeletionProtection = types.BoolValue(cluster.GetDeletionProtection())
	if windows := cluster.GetMaintenanceWindows(); windows != nil {
		state.MaintenanceWindows, state.MaintenanceWindow = maintenance.Flatten(ctx, state.MaintenanceWindows, windows, false, respDiagnostics)
	} else {
		state.MaintenanceWindows = types.ObjectNull(maintenance.AttrTypes)
		state.MaintenanceWindow = mdbcommon.FlattenMaintenanceWindow[
			mysql.MaintenanceWindow,
			mysql.WeeklyMaintenanceWindow,
			mysql.AnytimeMaintenanceWindow,
			mysql.WeeklyMaintenanceWindow_WeekDay,
		](ctx, cluster.MaintenanceWindow, respDiagnostics)
	}
	state.SecurityGroupIds = mdbcommon.FlattenSetString(ctx, cluster.SecurityGroupIds, respDiagnostics)

	settings := state.MySQLConfig
	if state.Version.ValueString() != cluster.GetConfig().GetVersion() {
		// An upgrade may succeed even if the following settings update fails.
		// Refresh both the version and its settings schema before the next plan.
		settings = NewMsSettingsMapNull()
	}
	cfg := flattenConfig(ctx, settings, cluster.GetConfig(), respDiagnostics)

	state.Version = cfg.Version
	state.Resources = cfg.Resources
	state.Access = cfg.Access
	state.PerformanceDiagnostics = cfg.PerformanceDiagnostics
	state.DiskSizeAutoscaling = cfg.DiskSizeAutoscaling
	state.BackupRetainPeriodDays = cfg.BackupRetainPeriodDays
	state.BackupWindowStart = cfg.BackupWindowStart
	state.MySQLConfig = cfg.MySQLConfig
	state.ConnectionManager = cfg.ConnectionManager
	state.DiskEncryptionKeyId = mdbcommon.FlattenStringWrapper(ctx, cluster.DiskEncryptionKeyId, respDiagnostics)
}

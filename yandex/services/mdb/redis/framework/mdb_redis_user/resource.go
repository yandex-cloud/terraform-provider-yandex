package mdb_redis_user

import (
	"context"
	"fmt"
	"github.com/yandex-cloud/go-sdk/v2/services/mdb/redis/v1"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/redis/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	provider_config "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/resourceid"
	customstringplanmodifier "github.com/yandex-cloud/terraform-provider-yandex/pkg/stringplanmodifier"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/validate"
	"google.golang.org/grpc/codes"
)

const (
	yandexMDBRedisUserCreateTimeout   = 45 * time.Minute
	yandexMDBRedisUserUpdateTimeout   = 60 * time.Minute
	yandexMDBRedisUserDeleteTimeout   = 20 * time.Minute
	defaultName                       = "default"
	sanitizePayloadDeprecationMessage = "WARNING: The sanitize-payload parameter is deprecated and no longer affects user permissions."
)

type bindingResource struct {
	providerConfig *provider_config.Config
}

func NewResource() resource.Resource {
	return &bindingResource{}
}

func (r *bindingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdb_redis_user"
}

func (r *bindingResource) Configure(_ context.Context,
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

func (r *bindingResource) Schema(ctx context.Context,
	_ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Redis user within the Yandex Cloud. For more information, see [the official documentation](https://yandex.cloud/docs/managed-redis/).",
		Attributes: map[string]schema.Attribute{
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Update: true,
				Delete: true,
			}),
			"id": schema.StringAttribute{
				MarkdownDescription: common.ResourceDescriptions["id"],
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"cluster_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the cluster to which user belongs to.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the user.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"passwords": schema.SetAttribute{
				ElementType:         basetypes.StringType{},
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Set of user passwords",
				Validators: []validator.Set{
					setvalidator.SizeBetween(1, 1),
					setvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("password_wo")),
				},
			},
			"password_wo": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
				MarkdownDescription: "User password. This attribute is write-only and is not stored in state. Requires `password_wo_version` to trigger updates. Write-only arguments are supported in Terraform 1.11 and later.",
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("password_wo_version")),
				},
			},
			"password_wo_version": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "A version number for the write-only password. Increment this to trigger a password update.",
				Validators: []validator.Int64{
					int64validator.AlsoRequires(path.MatchRelative().AtParent().AtName("password_wo")),
				},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Is redis user enabled.",
				Optional:            true,
				Default:             booldefault.StaticBool(true),
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"acl_options": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Raw ACL string which has been inserted into the Redis",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					customstringplanmodifier.RequiresRefreshIf(
						func(ctx context.Context, req planmodifier.StringRequest, resp *customstringplanmodifier.RequiresRefreshIfFuncResponse) {
							var plan, state User
							resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
							resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
							if resp.Diagnostics.HasError() {
								return
							}

							resp.RequiresRefresh = !plan.Permissions.Equal(state.Permissions) ||
								!plan.Enabled.Equal(state.Enabled)
						},
						"Refresh ACL options if permissions or enabled modified",
						"Refresh ACL options if permissions or enabled modified",
					),
				},
			},
			"permissions": schema.SingleNestedAttribute{
				MarkdownDescription: "Set of permissions granted to the user.",
				Optional:            true,
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"commands": schema.StringAttribute{
						MarkdownDescription: "Commands user can execute.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"categories": schema.StringAttribute{
						MarkdownDescription: "Command categories user has permissions to.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"patterns": schema.StringAttribute{
						MarkdownDescription: "Keys patterns user has permission to.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"pub_sub_channels": schema.StringAttribute{
						MarkdownDescription: "Channel patterns user has permissions to.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"sanitize_payload": schema.StringAttribute{
						MarkdownDescription: "Deprecated. This parameter no longer affects user permissions.",
						DeprecationMessage:  sanitizePayloadDeprecationMessage,
						Optional:            true,
						Computed:            true,
						Validators: []validator.String{
							stringvalidator.OneOfCaseInsensitive(
								"sanitize-payload",
								"skip-sanitize-payload",
							),
						},
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"databases": schema.StringAttribute{
						MarkdownDescription: "Databases user has access to. Accepts \"alldbs\", \"resetdbs\", or comma-separated list of database numbers (e.g. \"0,1,5\").",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
				},

				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *bindingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state User
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	cid := state.ClusterID.ValueString()
	userName := state.Name.ValueString()
	user, err := redissdk.NewUserClient(r.providerConfig.SDKv2).Get(ctx, &redis.GetUserRequest{
		ClusterId: cid,
		UserName:  userName,
	})

	if err != nil {
		f := resp.Diagnostics.AddError
		if validate.IsStatusWithCode(err, codes.NotFound) {
			resp.State.RemoveResource(ctx)
			f = resp.Diagnostics.AddWarning
		}

		f(
			"Failed to Read resource",
			"Error while requesting API to get Redis user:"+err.Error(),
		)
		return
	}
	resp.Diagnostics.Append(userToState(ctx, user, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state.Id = types.StringValue(resourceid.Construct(cid, userName))
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *bindingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan User
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	var passwordWo types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password_wo"), &passwordWo)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, yandexMDBRedisUserCreateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	cid := plan.ClusterID.ValueString()
	userPlan, diags := userFromState(ctx, &plan, passwordWo)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid, userPlan)
	if resp.Diagnostics.HasError() {
		return
	}

	id := types.StringValue(resourceid.Construct(cid, userPlan.Name))
	userRead(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, &plan)
	plan.Id = id
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func getUpdatePaths(ctx context.Context, diags *diag.Diagnostics, plan, state User) []string {
	var updatePaths []string

	if !plan.Permissions.Equal(state.Permissions) {
		var planPermissions, statePermissions Permissions
		const permissionsPrefix = "permissions."

		diags.Append(plan.Permissions.As(ctx, &planPermissions, basetypes.ObjectAsOptions{})...)
		diags.Append(state.Permissions.As(ctx, &statePermissions, basetypes.ObjectAsOptions{})...)

		if !planPermissions.Patterns.Equal(statePermissions.Patterns) {
			updatePaths = append(updatePaths, permissionsPrefix+"patterns")
		}
		if !planPermissions.Commands.Equal(statePermissions.Commands) {
			updatePaths = append(updatePaths, permissionsPrefix+"commands")
		}
		if !planPermissions.Categories.Equal(statePermissions.Categories) {
			updatePaths = append(updatePaths, permissionsPrefix+"categories")
		}
		if !planPermissions.PubSubChannels.Equal(statePermissions.PubSubChannels) {
			updatePaths = append(updatePaths, permissionsPrefix+"pub_sub_channels")
		}
		if !planPermissions.Databases.Equal(statePermissions.Databases) {
			updatePaths = append(updatePaths, permissionsPrefix+"databases")
		}
	}

	if !plan.Enabled.Equal(state.Enabled) {
		updatePaths = append(updatePaths, "enabled")
	}

	passwordsChanged := !plan.Passwords.IsNull() && !plan.Passwords.Equal(state.Passwords)
	passwordWoVersionChanged := !plan.PasswordWoVersion.IsNull() && !plan.PasswordWoVersion.Equal(state.PasswordWoVersion)
	if passwordsChanged || passwordWoVersionChanged {
		updatePaths = append(updatePaths, "passwords")
	}

	return updatePaths
}

func (r *bindingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state User
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	var passwordWo types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password_wo"), &passwordWo)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, diags := plan.Timeouts.Update(ctx, yandexMDBRedisUserUpdateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	updatePaths := getUpdatePaths(ctx, &resp.Diagnostics, plan, state)
	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.PasswordWoVersion.IsNull() && !plan.PasswordWoVersion.Equal(state.PasswordWoVersion) && (passwordWo.IsNull() || passwordWo.IsUnknown()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("password_wo"),
			"Missing Redis user password",
			"password_wo must be configured when password_wo_version changes",
		)
		return
	}

	userPlan, diags := userFromState(ctx, &plan, passwordWo)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(updatePaths) > 0 {
		updateUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, plan.ClusterID.ValueString(), userPlan, updatePaths)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	userRead(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *bindingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state User
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, yandexMDBRedisUserDeleteTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	cid := state.ClusterID.ValueString()
	name := state.Name.ValueString()
	if name == defaultName {
		return
	}
	deleteUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid, name)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *bindingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	clusterId, userName, err := resourceid.Deconstruct(req.ID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			err.Error(),
		)
		return
	}

	user := readUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, clusterId, userName)
	if resp.Diagnostics.HasError() {
		return
	}
	var state User
	resp.Diagnostics.Append(userToState(ctx, user, &state)...)

	state.Timeouts = timeouts.Value{
		Object: types.ObjectNull(map[string]attr.Type{
			"create": types.StringType,
			"delete": types.StringType,
			"update": types.StringType,
		}),
	}

	diags := resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

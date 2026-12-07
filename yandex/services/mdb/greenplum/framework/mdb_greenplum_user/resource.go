package mdb_greenplum_user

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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/greenplum/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	provider_config "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/resourceid"
	"google.golang.org/protobuf/proto"
)

const (
	yandexMDBGreenplumUserDefaultTimeout = 120 * time.Minute
	yandexMDBGreenplumUserUpdateTimeout  = 120 * time.Minute
)

type bindingResource struct {
	providerConfig *provider_config.Config
}

func NewResource() resource.Resource {
	return &bindingResource{}
}

func (r *bindingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdb_greenplum_user"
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

func getSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		MarkdownDescription: "Manages a Greenplum user within the Yandex Cloud.",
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
			"password": schema.StringAttribute{
				MarkdownDescription: "The password of the user.",
				Optional:            true,
				Sensitive:           true,
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("password_wo")),
				},
			},
			"password_wo": schema.StringAttribute{
				MarkdownDescription: "The password of the user. This attribute is write-only and is not stored in state. Requires `password_wo_version` to trigger updates. Write-only arguments are supported in Terraform 1.11 and later.",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("password_wo_version")),
				},
			},
			"password_wo_version": schema.Int64Attribute{
				MarkdownDescription: "A version number for the write-only password. Increment this to trigger a password update.",
				Optional:            true,
				Validators: []validator.Int64{
					int64validator.AlsoRequires(path.MatchRelative().AtParent().AtName("password_wo")),
				},
			},
			"settings": schema.SingleNestedAttribute{
				MarkdownDescription: "Database and connection pooler settings for the user.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"pool_mode": schema.StringAttribute{
						MarkdownDescription: "Pool mode: SESSION, TRANSACTION, or POOL_MODE_UNSPECIFIED to inherit the cluster setting. If omitted, preserves the existing value; on creation, inherits the cluster setting.",
						Optional:            true,
						Computed:            true,
						Validators:          []validator.String{stringvalidator.OneOf("POOL_MODE_UNSPECIFIED", "SESSION", "TRANSACTION")},
						PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
					},
					"pool_size": schema.Int64Attribute{
						MarkdownDescription: "Server pool size. Zero disables the limit. If omitted, preserves the existing value; on creation, inherits the cluster setting.",
						Optional:            true,
						Computed:            true,
						Validators:          []validator.Int64{int64validator.AtLeast(0)},
						PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
					},
					"pool_client_idle_timeout": schema.Int64Attribute{
						MarkdownDescription: "Client idle timeout in seconds outside a transaction. Zero disables the timeout. If omitted, preserves the existing value; on creation, inherits the cluster setting.",
						Optional:            true,
						Computed:            true,
						Validators:          []validator.Int64{int64validator.AtLeast(0)},
						PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
					},
					"pool_idle_in_transaction_timeout": schema.Int64Attribute{
						MarkdownDescription: "Client idle timeout in seconds inside a transaction. Zero disables the timeout. If omitted, preserves the existing value; on creation, inherits the cluster setting.",
						Optional:            true,
						Computed:            true,
						Validators:          []validator.Int64{int64validator.AtLeast(0)},
						PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
					},
					"pool_discard": schema.BoolAttribute{
						MarkdownDescription: "Clean up connections when returned to the pool. If omitted, preserves the existing value; on creation, uses the service default.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"resource_group": schema.StringAttribute{
				MarkdownDescription: "The resource group of the user.",
				Optional:            true,
			},
		},
	}
}

func (r *bindingResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = getSchema(ctx)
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
	user := readUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid, userName)
	if resp.Diagnostics.HasError() || user == nil {
		return
	}

	userToState(user, &state)

	state.Id = types.StringValue(resourceid.Construct(cid, userName))
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func greenplumUserLegacyPassword(user *User) string {
	if user.Password == nil {
		return ""
	}
	return *user.Password
}

func greenplumUserPasswordForCreate(plan *User, passwordWo types.String) string {
	if !passwordWo.IsNull() && !passwordWo.IsUnknown() {
		return passwordWo.ValueString()
	}
	return greenplumUserLegacyPassword(plan)
}

func greenplumUserPasswordChange(plan, state *User, passwordWo types.String) (string, bool, diag.Diagnostics) {
	password := greenplumUserLegacyPassword(plan)
	passwordChanged := plan.Password != nil && (state.Password == nil || *plan.Password != *state.Password)

	if plan.PasswordWoVersion.IsNull() || plan.PasswordWoVersion.Equal(state.PasswordWoVersion) {
		return password, passwordChanged, nil
	}
	if passwordWo.IsNull() || passwordWo.IsUnknown() {
		diagnostics := diag.Diagnostics{}
		diagnostics.AddAttributeError(
			path.Root("password_wo"),
			"Missing Greenplum user password",
			"password_wo must be configured when password_wo_version changes",
		)
		return "", false, diagnostics
	}

	return passwordWo.ValueString(), true, nil
}

func (r *bindingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan User
	diags := userFromPlan(ctx, req.Plan, &plan, nil)
	resp.Diagnostics.Append(diags...)
	var passwordWo types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password_wo"), &passwordWo)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, yandexMDBGreenplumUserDefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	cid := plan.ClusterID.ValueString()
	userPlan := userFromState(&plan, greenplumUserPasswordForCreate(&plan, passwordWo))

	createUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid, userPlan)
	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshSettings(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		state := User{
			Id:        types.StringValue(resourceid.Construct(cid, userPlan.Name)),
			ClusterID: plan.ClusterID,
			Name:      plan.Name,
			Timeouts: timeouts.Value{
				Object: types.ObjectNull(plan.Timeouts.AttributeTypes(ctx)),
			},
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		return
	}

	plan.Id = types.StringValue(resourceid.Construct(cid, userPlan.Name))
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func getUpdatePaths(plan, state *greenplum.User, passwordChanged bool) []string {
	var updatePaths []string
	if passwordChanged {
		updatePaths = append(updatePaths, "user.password")
	}
	if state.ResourceGroup != plan.ResourceGroup {
		updatePaths = append(updatePaths, "user.resource_group")
	}
	if plan.GetSettings().GetPoolMode() != state.GetSettings().GetPoolMode() {
		updatePaths = append(updatePaths, "user.settings.pool_mode")
	}
	if !proto.Equal(plan.GetSettings().GetPoolSize(), state.GetSettings().GetPoolSize()) {
		updatePaths = append(updatePaths, "user.settings.pool_size")
	}
	if !proto.Equal(plan.GetSettings().GetPoolClientIdleTimeout(), state.GetSettings().GetPoolClientIdleTimeout()) {
		updatePaths = append(updatePaths, "user.settings.pool_client_idle_timeout")
	}
	if !proto.Equal(plan.GetSettings().GetPoolIdleInTransactionTimeout(), state.GetSettings().GetPoolIdleInTransactionTimeout()) {
		updatePaths = append(updatePaths, "user.settings.pool_idle_in_transaction_timeout")
	}
	if !proto.Equal(plan.GetSettings().GetPoolDiscard(), state.GetSettings().GetPoolDiscard()) {
		updatePaths = append(updatePaths, "user.settings.pool_discard")
	}
	return updatePaths
}

func userFromPlan(ctx context.Context, plan tfsdk.Plan, user *User, previousSettings *userSettings) diag.Diagnostics {
	var settings types.Object
	diags := plan.GetAttribute(ctx, path.Root("settings"), &settings)
	if diags.HasError() {
		return diags
	}

	if settings.IsUnknown() {
		var value any = previousSettings
		if previousSettings == nil {
			value = types.ObjectNull(settings.AttributeTypes(ctx))
		}
		diags.Append(plan.SetAttribute(ctx, path.Root("settings"), value)...)
		if diags.HasError() {
			return diags
		}
	}

	diags.Append(plan.Get(ctx, user)...)
	return diags
}

func (r *bindingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan User
	var state User
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(userFromPlan(ctx, req.Plan, &plan, state.Settings)...)
	var passwordWo types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password_wo"), &passwordWo)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, diags := plan.Timeouts.Update(ctx, yandexMDBGreenplumUserUpdateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	cid := plan.ClusterID.ValueString()
	password, passwordChanged, passwordDiags := greenplumUserPasswordChange(&plan, &state, passwordWo)
	resp.Diagnostics.Append(passwordDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	userState := userFromState(&state, greenplumUserLegacyPassword(&state))
	userPlan := userFromState(&plan, password)
	updatePaths := getUpdatePaths(userPlan, userState, passwordChanged)

	if len(updatePaths) > 0 {
		updateUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid, userPlan, updatePaths)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshSettings(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		resp.State = req.State
		return
	}

	plan.Id = types.StringValue(resourceid.Construct(cid, userPlan.Name))
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *bindingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state User
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, yandexMDBGreenplumUserDefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	cid := state.ClusterID.ValueString()
	dbName := state.Name.ValueString()
	deleteUser(ctx, r.providerConfig.SDKv2, &resp.Diagnostics, cid, dbName)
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
	if resp.Diagnostics.HasError() || user == nil {
		return
	}
	var state User
	userToState(user, &state)
	state.Id = types.StringValue(req.ID)
	state.ClusterID = types.StringValue(clusterId)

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

func (r *bindingResource) refreshSettings(ctx context.Context, user *User, diagnostics *diag.Diagnostics) {
	remote := readUser(
		ctx,
		r.providerConfig.SDKv2,
		diagnostics,
		user.ClusterID.ValueString(),
		user.Name.ValueString(),
	)
	if diagnostics.HasError() {
		return
	}
	if remote == nil {
		diagnostics.AddError(
			"Error reading Greenplum user",
			"The user was not returned after a successful operation.",
		)
		return
	}

	user.Settings = settingsToState(remote.GetSettings(), user.Settings)
}

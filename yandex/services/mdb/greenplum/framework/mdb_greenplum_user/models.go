package mdb_greenplum_user

import (
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/greenplum/v1"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type userSettings struct {
	PoolMode                     types.String `tfsdk:"pool_mode"`
	PoolSize                     types.Int64  `tfsdk:"pool_size"`
	PoolClientIdleTimeout        types.Int64  `tfsdk:"pool_client_idle_timeout"`
	PoolIdleInTransactionTimeout types.Int64  `tfsdk:"pool_idle_in_transaction_timeout"`
	PoolDiscard                  types.Bool   `tfsdk:"pool_discard"`
}

type User struct {
	Settings          *userSettings  `tfsdk:"settings"`
	Id                types.String   `tfsdk:"id"`
	ClusterID         types.String   `tfsdk:"cluster_id"`
	Name              types.String   `tfsdk:"name"`
	Password          *string        `tfsdk:"password"`
	PasswordWo        types.String   `tfsdk:"password_wo"`
	PasswordWoVersion types.Int64    `tfsdk:"password_wo_version"`
	ResourceGroup     types.String   `tfsdk:"resource_group"`
	Timeouts          timeouts.Value `tfsdk:"timeouts"`
}

type dataSourceUser struct {
	Settings      *userSettings  `tfsdk:"settings"`
	Id            types.String   `tfsdk:"id"`
	ClusterID     types.String   `tfsdk:"cluster_id"`
	Name          types.String   `tfsdk:"name"`
	Password      *string        `tfsdk:"password"`
	ResourceGroup types.String   `tfsdk:"resource_group"`
	Timeouts      timeouts.Value `tfsdk:"timeouts"`
}

func userToState(user *greenplum.User, state *User) {
	state.Settings = settingsToState(user.GetSettings(), state.Settings)
	state.Name = types.StringValue(user.Name)
	state.ResourceGroup = types.StringValue(user.ResourceGroup)
	state.PasswordWo = types.StringNull()
}

func dataSourceUserToState(user *greenplum.User, state *dataSourceUser) {
	state.Settings = settingsToState(user.GetSettings(), state.Settings)
	state.Name = types.StringValue(user.Name)
	state.ResourceGroup = types.StringValue(user.ResourceGroup)
}

func userFromState(state *User, password string) *greenplum.User {
	return &greenplum.User{
		Settings:      settingsFromState(state.Settings),
		Name:          state.Name.ValueString(),
		Password:      password,
		ResourceGroup: state.ResourceGroup.ValueString(),
	}
}

func settingsToState(settings *greenplum.UserSettingsConfig, previous *userSettings) *userSettings {
	result := &userSettings{}
	hasValues := false
	if mode := settings.GetPoolMode(); mode != greenplum.UserSettingsConfig_POOL_MODE_UNSPECIFIED || (previous != nil && !previous.PoolMode.IsNull() && !previous.PoolMode.IsUnknown()) {
		result.PoolMode = types.StringValue(mode.String())
		hasValues = true
	} else {
		result.PoolMode = types.StringNull()
	}
	if value := settings.GetPoolSize(); value != nil {
		result.PoolSize = types.Int64Value(value.GetValue())
		hasValues = true
	} else {
		result.PoolSize = types.Int64Null()
	}
	if value := settings.GetPoolClientIdleTimeout(); value != nil {
		result.PoolClientIdleTimeout = types.Int64Value(value.GetValue())
		hasValues = true
	} else {
		result.PoolClientIdleTimeout = types.Int64Null()
	}
	if value := settings.GetPoolIdleInTransactionTimeout(); value != nil {
		result.PoolIdleInTransactionTimeout = types.Int64Value(value.GetValue())
		hasValues = true
	} else {
		result.PoolIdleInTransactionTimeout = types.Int64Null()
	}

	if value := settings.GetPoolDiscard(); value != nil {
		result.PoolDiscard = types.BoolValue(value.GetValue())
		hasValues = true
	} else {
		result.PoolDiscard = types.BoolNull()
	}

	if !hasValues && previous == nil {
		return nil
	}

	return result
}

func settingsFromState(settings *userSettings) *greenplum.UserSettingsConfig {
	if settings == nil {
		return nil
	}

	result := &greenplum.UserSettingsConfig{}
	hasValues := false
	if !settings.PoolMode.IsNull() && !settings.PoolMode.IsUnknown() {
		result.PoolMode = greenplum.UserSettingsConfig_PoolMode(greenplum.UserSettingsConfig_PoolMode_value[settings.PoolMode.ValueString()])
		hasValues = true
	}
	if !settings.PoolSize.IsNull() && !settings.PoolSize.IsUnknown() {
		result.PoolSize = wrapperspb.Int64(settings.PoolSize.ValueInt64())
		hasValues = true
	}
	if !settings.PoolClientIdleTimeout.IsNull() && !settings.PoolClientIdleTimeout.IsUnknown() {
		result.PoolClientIdleTimeout = wrapperspb.Int64(settings.PoolClientIdleTimeout.ValueInt64())
		hasValues = true
	}
	if !settings.PoolIdleInTransactionTimeout.IsNull() && !settings.PoolIdleInTransactionTimeout.IsUnknown() {
		result.PoolIdleInTransactionTimeout = wrapperspb.Int64(settings.PoolIdleInTransactionTimeout.ValueInt64())
		hasValues = true
	}

	if !settings.PoolDiscard.IsNull() && !settings.PoolDiscard.IsUnknown() {
		result.PoolDiscard = wrapperspb.Bool(settings.PoolDiscard.ValueBool())
		hasValues = true
	}

	if !hasValues {
		return nil
	}

	return result
}

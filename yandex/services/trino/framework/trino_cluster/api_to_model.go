package trino_cluster

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/trino/v1"

	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/timestamp"
)

func ClusterToState(ctx context.Context, cluster *trino.Cluster, state *ClusterModel) diag.Diagnostics {
	return clusterToState(ctx, cluster, state, false)
}

func clusterToState(ctx context.Context, cluster *trino.Cluster, state *ClusterModel, datasource bool) diag.Diagnostics {
	tflog.Debug(ctx, fmt.Sprintf("clusterToState: Trino cluster state: %+v", state))
	tflog.Debug(ctx, fmt.Sprintf("clusterToState: Received Trino cluster data: %+v", cluster))

	state.FolderId = types.StringValue(cluster.GetFolderId())
	state.CreatedAt = types.StringValue(timestamp.Get(cluster.GetCreatedAt()))
	state.Name = types.StringValue(cluster.GetName())
	state.DeletionProtection = types.BoolValue(cluster.GetDeletionProtection())
	state.ServiceAccountId = types.StringValue(cluster.ServiceAccountId)

	// Do not override state.Description if it is null and server returned description=""
	// otherwise we will get "Provider produced inconsistent result after apply"
	// Same principle applies to other attributes that can be null or empty.
	newDescription := types.StringValue(cluster.GetDescription())
	if !stringsAreEqual(state.Description, newDescription) {
		state.Description = newDescription
	}

	state.Version = types.StringValue(cluster.GetTrino().GetVersion())

	additionalProperties, diags := types.MapValueFrom(ctx, types.StringType, cluster.GetTrino().GetAdditionalProperties())
	if diags.HasError() {
		return diags
	}
	if state.AdditionalProperties.IsUnknown() || !mapsAreEqual(state.AdditionalProperties, additionalProperties) {
		state.AdditionalProperties = additionalProperties
	}

	labels, diags := types.MapValueFrom(ctx, types.StringType, cluster.Labels)
	if diags.HasError() {
		return diags
	}
	if !mapsAreEqual(state.Labels, labels) {
		state.Labels = labels
	}

	subnetIds, diags := nullableStringSliceToSet(ctx, cluster.GetNetwork().GetSubnetIds())
	if diags.HasError() {
		return diags
	}
	if !setsAreEqual(state.SubnetIds, subnetIds) {
		state.SubnetIds = subnetIds
	}

	securityGroupIds, diags := nullableStringSliceToSet(ctx, cluster.GetNetwork().GetSecurityGroupIds())
	if diags.HasError() {
		return diags
	}
	if !setsAreEqual(state.SecurityGroupIds, securityGroupIds) {
		state.SecurityGroupIds = securityGroupIds
	}

	state.PrivateAccess = types.BoolValue(cluster.GetNetwork().GetPrivateAccess().GetEnabled())

	state.Coordinator = coordinatorValueFromAPI(cluster.GetTrino().GetCoordinatorConfig())

	worker, diags := workerValueFromAPI(ctx, cluster.GetTrino().GetWorkerConfig())
	if diags.HasError() {
		return diags
	}
	state.Worker = worker

	tlsValue, diags := tlsValueFromAPI(ctx, cluster.GetTrino().GetTls())
	if diags.HasError() {
		return diags
	}
	if !tlsValuesAreEqual(state.Tls, tlsValue) {
		state.Tls = tlsValue
	}

	retryPolicy, diags := retryPolicyValueFromAPI(ctx, cluster.GetTrino().GetRetryPolicy())
	if diags.HasError() {
		return diags
	}
	state.RetryPolicy = retryPolicy

	eventListeners, diags := eventListenersValueFromAPI(ctx, cluster.GetTrino().GetEventListeners())
	if diags.HasError() {
		return diags
	}
	if !eventListenersValuesAreEqual(state.EventListeners, eventListeners) {
		state.EventListeners = eventListeners
	}

	loggingConfig, diags := loggingValueFromAPI(cluster.GetLogging())
	if diags.HasError() {
		return diags
	}
	if !state.Logging.IsNull() || loggingConfig.IsNull() || loggingConfig.Enabled.ValueBool() {
		state.Logging = loggingConfig
	}

	if windows := cluster.GetMaintenanceWindows(); windows != nil {
		state.MaintenanceWindows, state.MaintenanceWindow = maintenance.FlattenTyped(ctx, state.MaintenanceWindows, state.MaintenanceWindow, windows, datasource, &diags)
		if diags.HasError() {
			return diags
		}
	} else {
		state.MaintenanceWindows = types.ObjectNull(maintenance.AttrTypes)
		maintenanceWindow, diags := maintenanceWindowFromAPI(cluster.GetMaintenanceWindow())
		if diags.HasError() {
			return diags
		}
		state.MaintenanceWindow = maintenanceWindow
	}

	newResourceGroupsModel := ResourceGroupsFromAPI(cluster.GetTrino().GetResourceManagement().GetResourceGroups())
	equal, diags := resourceGroupsAreEqual(state.ResourceGroupsJson, newResourceGroupsModel)
	if diags.HasError() {
		return diags
	}
	if !equal {
		newResourceGroupsValue, err := json.Marshal(newResourceGroupsModel)
		if err != nil {
			diags.AddError("Failed to marshal Resource Groups", err.Error())
			return diags
		}
		state.ResourceGroupsJson = types.StringValue(string(newResourceGroupsValue))
	}

	queryProperties, diags := types.MapValueFrom(ctx, types.StringType, cluster.GetTrino().GetResourceManagement().GetQuery().GetProperties())
	if diags.HasError() {
		return diags
	}
	if !mapsAreEqual(state.QueryProperties, queryProperties) {
		state.QueryProperties = queryProperties
	}

	return diags
}

func coordinatorValueFromAPI(cfg *trino.CoordinatorConfig) CoordinatorValue {
	if cfg == nil {
		return NewCoordinatorValueNull()
	}

	return CoordinatorValue{
		ResourcePresetId: types.StringValue(cfg.GetResources().GetResourcePresetId()),
		state:            attr.ValueStateKnown,
	}
}

func workerValueFromAPI(ctx context.Context, cfg *trino.WorkerConfig) (WorkerValue, diag.Diagnostics) {
	if cfg == nil {
		return NewWorkerValueNull(), diag.Diagnostics{}
	}

	value := WorkerValue{
		FixedScale:       basetypes.NewObjectNull(FixedScaleValue{}.AttributeTypes(ctx)),
		AutoScale:        basetypes.NewObjectNull(AutoScaleValue{}.AttributeTypes(ctx)),
		ResourcePresetId: types.StringValue(cfg.GetResources().GetResourcePresetId()),
		state:            attr.ValueStateKnown,
	}

	switch scale := cfg.GetScalePolicy().GetScaleType().(type) {
	case *trino.WorkerConfig_WorkerScalePolicy_FixedScale:
		object, diags := FixedScaleValue{
			Count: types.Int64Value(scale.FixedScale.GetCount()),
			state: attr.ValueStateKnown,
		}.ToObjectValue(ctx)
		if diags.HasError() {
			return NewWorkerValueNull(), diags
		}
		value.FixedScale = object
	case *trino.WorkerConfig_WorkerScalePolicy_AutoScale:
		object, diags := AutoScaleValue{
			MaxCount: types.Int64Value(scale.AutoScale.GetMaxCount()),
			MinCount: types.Int64Value(scale.AutoScale.GetMinCount()),
			state:    attr.ValueStateKnown,
		}.ToObjectValue(ctx)
		if diags.HasError() {
			return NewWorkerValueNull(), diags
		}
		value.AutoScale = object
	}

	return value, diag.Diagnostics{}
}

func tlsValueFromAPI(ctx context.Context, cfg *trino.TLSConfig) (TlsValue, diag.Diagnostics) {
	if cfg == nil {
		return NewTlsValueNull(), diag.Diagnostics{}
	}
	trustedCertificates, diags := nullableStringSliceToList(ctx, cfg.GetTrustedCertificates())
	if diags.HasError() {
		return NewTlsValueUnknown(), diags
	}
	value := TlsValue{
		state:               attr.ValueStateKnown,
		TrustedCertificates: trustedCertificates,
	}
	return value, diags
}

func retryPolicyValueFromAPI(ctx context.Context, cfg *trino.RetryPolicyConfig) (RetryPolicyValue, diag.Diagnostics) {
	if cfg == nil {
		return NewRetryPolicyValueNull(), diag.Diagnostics{}
	}

	additionalProperties, diags := types.MapValueFrom(ctx, types.StringType, cfg.AdditionalProperties)
	if diags.HasError() {
		return NewRetryPolicyValueUnknown(), diags
	}

	exchangeManagerAdditionalProperties, diags := types.MapValueFrom(ctx, types.StringType, cfg.GetExchangeManager().GetAdditionalProperties())
	if diags.HasError() {
		return NewRetryPolicyValueUnknown(), diags
	}

	exchangeManagerValue := ExchangeManagerValue{
		AdditionalProperties: exchangeManagerAdditionalProperties,
		state:                attr.ValueStateKnown,
	}

	if storage := cfg.GetExchangeManager().GetStorage(); storage != nil {
		switch storageType := storage.GetType().(type) {
		case *trino.ExchangeManagerStorage_ServiceS3_:
			serviceS3, dd := ServiceS3Value{state: attr.ValueStateKnown}.ToObjectValue(ctx)
			diags.Append(dd...)
			exchangeManagerValue.ServiceS3 = serviceS3
		case *trino.ExchangeManagerStorage_S3_:
			s3Value := S3Value{
				Bucket: types.StringValue(storageType.S3.GetBucket()),
				state:  attr.ValueStateKnown,
			}
			s3, dd := s3Value.ToObjectValue(ctx)
			diags.Append(dd...)
			exchangeManagerValue.S3 = s3
		}
	}
	if diags.HasError() {
		return NewRetryPolicyValueUnknown(), diags
	}

	exchangeManagerObject, diags := exchangeManagerValue.ToObjectValue(ctx)
	if diags.HasError() {
		return NewRetryPolicyValueUnknown(), diags
	}

	value := RetryPolicyValue{
		AdditionalProperties: additionalProperties,
		ExchangeManager:      exchangeManagerObject,
		Policy:               types.StringValue(trino.RetryPolicyConfig_RetryPolicy_name[int32(cfg.Policy)]),
		state:                attr.ValueStateKnown,
	}

	return value, diag.Diagnostics{}
}

func nullableStringSliceToSet(ctx context.Context, s []string) (types.Set, diag.Diagnostics) {
	if s == nil {
		return types.SetNull(types.StringType), diag.Diagnostics{}
	}

	return types.SetValueFrom(ctx, types.StringType, s)
}

func nullableStringSliceToList(ctx context.Context, s []string) (types.List, diag.Diagnostics) {
	if s == nil {
		return types.ListNull(types.StringType), diag.Diagnostics{}
	}

	return types.ListValueFrom(ctx, types.StringType, s)
}

func loggingValueFromAPI(cfg *trino.LoggingConfig) (LoggingValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	if cfg == nil {
		return NewLoggingValueNull(), diags
	}

	minLevel := types.StringValue(cfg.GetMinLevel().String())
	if cfg.GetMinLevel() == 0 {
		minLevel = types.StringNull()
	}

	loggingValue := LoggingValue{
		Enabled:    types.BoolValue(cfg.GetEnabled()),
		FolderId:   types.StringNull(),
		LogGroupId: types.StringNull(),
		MinLevel:   minLevel,
		state:      attr.ValueStateKnown,
	}

	switch t := cfg.GetDestination().(type) {
	case *trino.LoggingConfig_FolderId:
		loggingValue.FolderId = types.StringValue(t.FolderId)
	case *trino.LoggingConfig_LogGroupId:
		loggingValue.LogGroupId = types.StringValue(t.LogGroupId)
	default:
		diags.AddError("Failed to parse Trino cluster value received from Cloud API",
			"Logging destination has unexpected type")
		return NewLoggingValueNull(), diags
	}

	return loggingValue, diags
}

func maintenanceWindowFromAPI(mw *trino.MaintenanceWindow) (MaintenanceWindowValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	if mw == nil {
		return NewMaintenanceWindowValueNull(), diags
	}

	var res MaintenanceWindowValue
	switch policy := mw.GetPolicy().(type) {
	case *trino.MaintenanceWindow_Anytime:
		res = MaintenanceWindowValue{
			MaintenanceWindowType: types.StringValue("ANYTIME"),
			state:                 attr.ValueStateKnown,
		}
	case *trino.MaintenanceWindow_WeeklyMaintenanceWindow:
		day := trino.WeeklyMaintenanceWindow_WeekDay_name[int32(policy.WeeklyMaintenanceWindow.GetDay())]
		res = MaintenanceWindowValue{
			MaintenanceWindowType: types.StringValue("WEEKLY"),
			Day:                   types.StringValue(day),
			Hour:                  types.Int64Value(policy.WeeklyMaintenanceWindow.GetHour()),
			state:                 attr.ValueStateKnown,
		}
	default:
		diags.AddError(
			"Failed to parse Trino maintenance window received from Cloud API",
			"Maintenance window has unexpected type",
		)
		return NewMaintenanceWindowValueNull(), diags
	}

	return res, diags
}

func resourceGroupsAreEqual(state types.String, newConfig *ResourceGroups) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	if newConfig == nil && state.IsNull() {
		return true, diags
	}
	if newConfig == nil || state.IsNull() {
		return false, diags
	}
	if state.ValueString() == "" {
		return false, diags
	}

	stateConfig := ResourceGroups{}
	if err := json.Unmarshal([]byte(state.ValueString()), &stateConfig); err != nil {
		diags.AddError("Failed to unmarshal Resource Groups", err.Error())
		return false, diags
	}

	return stateConfig.Equal(newConfig), diags
}

func eventListenersValueFromAPI(ctx context.Context, cfg *trino.EventListenersConfig) (EventListenersValue, diag.Diagnostics) {
	if cfg.GetDataCatalog() == nil {
		return NewEventListenersValueNull(), nil
	}
	dataCatalog, diags := (DataCatalogValue{state: attr.ValueStateKnown}).ToObjectValue(ctx)
	if diags.HasError() {
		return NewEventListenersValueUnknown(), diags
	}
	return EventListenersValue{
		DataCatalog: dataCatalog,
		state:       attr.ValueStateKnown,
	}, diags
}

package trino_cluster

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/trino/v1"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/yandex-cloud/terraform-provider-yandex/pkg/converter"
)

func cpuUtilizationTargetValidator() validator.Int64 {
	return int64validator.Between(10, 100)
}

func queryMemoryUtilizationTargetValidator() validator.Int64 {
	return int64validator.Between(30, 100)
}

func scaleDownStabilizationWindowValidator() validator.String {
	return durationBetweenValidator{min: time.Minute, max: time.Hour}
}

func scaleToZeroIdleTimeoutValidator() validator.String {
	return durationBetweenValidator{min: time.Minute, max: 24 * time.Hour}
}

func drainTimeoutValidator() validator.String {
	return durationBetweenValidator{min: time.Minute, max: 24 * time.Hour}
}

type durationBetweenValidator struct {
	min time.Duration
	max time.Duration
}

func (v durationBetweenValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if isNullOrUnknown(req.ConfigValue) {
		return
	}

	value, err := time.ParseDuration(req.ConfigValue.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid duration", err.Error())
		return
	}
	if value < v.min || value > v.max {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid duration",
			fmt.Sprintf("Value must be between %s and %s, got: %s", v.min, v.max, req.ConfigValue.ValueString()),
		)
	}
}

func (v durationBetweenValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be a duration between %s and %s", v.min, v.max)
}

func (v durationBetweenValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func scalingConfigToAPI(ctx context.Context, object types.Object) (*trino.AutoScalePolicy_ScalingConfig, diag.Diagnostics) {
	if isNullOrUnknown(object) {
		return nil, nil
	}

	valuable, diags := ScalingConfigType{}.ValueFromObject(ctx, object)
	if diags.HasError() {
		return nil, diags
	}
	value := valuable.(ScalingConfigValue)

	return &trino.AutoScalePolicy_ScalingConfig{
		CpuUtilizationTarget:         int64ToAPI(value.CpuUtilizationTarget),
		QueryMemoryUtilizationTarget: int64ToAPI(value.QueryMemoryUtilizationTarget),
		ScaleDownStabilizationWindow: converter.ParseDuration(value.ScaleDownStabilizationWindow.ValueString(), &diags),
		ScaleToZeroIdleTimeout:       converter.ParseDuration(value.ScaleToZeroIdleTimeout.ValueString(), &diags),
		DrainTimeout:                 converter.ParseDuration(value.DrainTimeout.ValueString(), &diags),
	}, diags
}

// scalingConfigFromAPI keeps the prior representation of equal values, for example "10m" and "600s".
func scalingConfigFromAPI(ctx context.Context, cfg *trino.AutoScalePolicy_ScalingConfig, prior types.Object) (types.Object, diag.Diagnostics) {
	var diags diag.Diagnostics

	priorValue := NewScalingConfigValueNull()
	if !isNullOrUnknown(prior) {
		valuable, dd := ScalingConfigType{}.ValueFromObject(ctx, prior)
		diags.Append(dd...)
		if diags.HasError() {
			return types.ObjectNull(ScalingConfigValue{}.AttributeTypes(ctx)), diags
		}
		priorValue = valuable.(ScalingConfigValue)
	}

	// The API omits an empty scaling_config.
	if cfg == nil && (priorValue.IsNull() || !isEmptyScalingConfig(priorValue)) {
		return types.ObjectNull(ScalingConfigValue{}.AttributeTypes(ctx)), diags
	}

	object, dd := ScalingConfigValue{
		CpuUtilizationTarget:         int64FromAPI(cfg.GetCpuUtilizationTarget()),
		QueryMemoryUtilizationTarget: int64FromAPI(cfg.GetQueryMemoryUtilizationTarget()),
		ScaleDownStabilizationWindow: durationFromAPI(cfg.GetScaleDownStabilizationWindow(), priorValue.ScaleDownStabilizationWindow, &diags),
		ScaleToZeroIdleTimeout:       durationFromAPI(cfg.GetScaleToZeroIdleTimeout(), priorValue.ScaleToZeroIdleTimeout, &diags),
		DrainTimeout:                 durationFromAPI(cfg.GetDrainTimeout(), priorValue.DrainTimeout, &diags),
		state:                        attr.ValueStateKnown,
	}.ToObjectValue(ctx)
	diags.Append(dd...)
	return object, diags
}

func scalingConfigFromWorker(worker WorkerValue) types.Object {
	if isNullOrUnknown(worker) || isNullOrUnknown(worker.AutoScale) {
		return types.ObjectNull(nil)
	}
	scalingConfig, ok := worker.AutoScale.Attributes()["scaling_config"].(types.Object)
	if !ok {
		return types.ObjectNull(nil)
	}
	return scalingConfig
}

func isEmptyScalingConfig(value ScalingConfigValue) bool {
	return value.CpuUtilizationTarget.IsNull() &&
		value.QueryMemoryUtilizationTarget.IsNull() &&
		value.ScaleDownStabilizationWindow.IsNull() &&
		value.ScaleToZeroIdleTimeout.IsNull() &&
		value.DrainTimeout.IsNull()
}

func int64ToAPI(value types.Int64) *wrapperspb.Int64Value {
	if isNullOrUnknown(value) {
		return nil
	}
	return wrapperspb.Int64(value.ValueInt64())
}

func int64FromAPI(value *wrapperspb.Int64Value) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}
	return types.Int64Value(value.GetValue())
}

func durationFromAPI(value *durationpb.Duration, prior types.String, diags *diag.Diagnostics) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(converter.GetDuration(value, prior.ValueString(), diags))
}

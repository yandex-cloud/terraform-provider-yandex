package trino_cluster

import (
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/trino/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
)

func autoScaleTestModel(t *testing.T, maxCount int64, scalingConfig ScalingConfigValue) ClusterModel {
	t.Helper()
	scalingConfigObject, diags := scalingConfig.ToObjectValue(t.Context())
	require.False(t, diags.HasError(), "%v", diags)
	autoScale, diags := AutoScaleValue{
		MinCount:      types.Int64Value(0),
		MaxCount:      types.Int64Value(maxCount),
		ScalingConfig: scalingConfigObject,
		state:         attr.ValueStateKnown,
	}.ToObjectValue(t.Context())
	require.False(t, diags.HasError(), "%v", diags)

	model := eventListenersTestModel(t, NewEventListenersValueNull())
	model.ResourceGroupsJson = types.StringValue("{}")
	model.Worker.FixedScale = types.ObjectNull(FixedScaleValue{}.AttributeTypes(t.Context()))
	model.Worker.AutoScale = autoScale
	return model
}

func fullScalingConfigValue() ScalingConfigValue {
	return ScalingConfigValue{
		CpuUtilizationTarget:         types.Int64Value(60),
		QueryMemoryUtilizationTarget: types.Int64Value(70),
		ScaleDownStabilizationWindow: types.StringValue("10m"),
		ScaleToZeroIdleTimeout:       types.StringValue("1800s"),
		DrainTimeout:                 types.StringValue("1h30m"),
		state:                        attr.ValueStateKnown,
	}
}

func fullScalingConfigProto() *trino.AutoScalePolicy_ScalingConfig {
	return &trino.AutoScalePolicy_ScalingConfig{
		CpuUtilizationTarget:         wrapperspb.Int64(60),
		QueryMemoryUtilizationTarget: wrapperspb.Int64(70),
		ScaleDownStabilizationWindow: durationpb.New(10 * time.Minute),
		ScaleToZeroIdleTimeout:       durationpb.New(30 * time.Minute),
		DrainTimeout:                 durationpb.New(90 * time.Minute),
	}
}

func cpuScalingConfigValue(target int64) ScalingConfigValue {
	return ScalingConfigValue{CpuUtilizationTarget: types.Int64Value(target), state: attr.ValueStateKnown}
}

func TestScalingConfigCreateRequest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value ScalingConfigValue
		want  *trino.AutoScalePolicy_ScalingConfig
	}{
		{"omitted", NewScalingConfigValueNull(), nil},
		{"empty", ScalingConfigValue{state: attr.ValueStateKnown}, &trino.AutoScalePolicy_ScalingConfig{}},
		{"partial", cpuScalingConfigValue(60), &trino.AutoScalePolicy_ScalingConfig{CpuUtilizationTarget: wrapperspb.Int64(60)}},
		{"full", fullScalingConfigValue(), fullScalingConfigProto()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := autoScaleTestModel(t, 4, tc.value)
			req, diags := BuildCreateClusterRequest(t.Context(), &model, &config.State{})
			require.False(t, diags.HasError(), "%v", diags)
			want := &trino.AutoScalePolicy{MaxCount: 4, ScalingConfig: tc.want}
			got := req.GetTrino().GetWorkerConfig().GetScalePolicy().GetAutoScale()
			require.True(t, proto.Equal(want, got), "want %v, got %v", want, got)
		})
	}
}

func TestScalingConfigUpdateRequest(t *testing.T) {
	workerMask := []string{"trino.worker_config"}
	for _, tc := range []struct {
		name       string
		state      ScalingConfigValue
		plan       ScalingConfigValue
		maxCount   int64
		wantMask   []string
		wantConfig *trino.AutoScalePolicy_ScalingConfig
	}{
		{"unchanged", fullScalingConfigValue(), fullScalingConfigValue(), 4, []string{}, fullScalingConfigProto()},
		{"add", NewScalingConfigValueNull(), fullScalingConfigValue(), 4, workerMask, fullScalingConfigProto()},
		{"remove one setting", fullScalingConfigValue(), cpuScalingConfigValue(60), 4, workerMask, &trino.AutoScalePolicy_ScalingConfig{CpuUtilizationTarget: wrapperspb.Int64(60)}},
		{"remove block resets settings", fullScalingConfigValue(), NewScalingConfigValueNull(), 4, workerMask, &trino.AutoScalePolicy_ScalingConfig{}},
		{"change max_count without settings", NewScalingConfigValueNull(), NewScalingConfigValueNull(), 5, workerMask, nil},
		{"change max_count with settings", cpuScalingConfigValue(60), cpuScalingConfigValue(60), 5, workerMask, &trino.AutoScalePolicy_ScalingConfig{CpuUtilizationTarget: wrapperspb.Int64(60)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := autoScaleTestModel(t, 4, tc.state)
			plan := autoScaleTestModel(t, tc.maxCount, tc.plan)
			req, diags := BuildUpdateClusterRequest(t.Context(), &state, &plan)
			require.False(t, diags.HasError(), "%v", diags)
			require.Equal(t, tc.wantMask, req.GetUpdateMask().GetPaths())
			want := &trino.AutoScalePolicy{MaxCount: tc.maxCount, ScalingConfig: tc.wantConfig}
			got := req.GetTrino().GetWorkerConfig().GetScalePolicy().GetAutoScale()
			require.True(t, proto.Equal(want, got), "want %v, got %v", want, got)
		})
	}
}

func TestScalingConfigFromAPI(t *testing.T) {
	normalized := fullScalingConfigValue()
	normalized.ScaleDownStabilizationWindow = types.StringValue("10m0s")
	normalized.ScaleToZeroIdleTimeout = types.StringValue("30m0s")
	normalized.DrainTimeout = types.StringValue("1h30m0s")

	changed := fullScalingConfigValue()
	changed.DrainTimeout = types.StringValue("20m")

	wantChanged := fullScalingConfigValue()
	wantChanged.DrainTimeout = types.StringValue("1h30m0s")

	empty := ScalingConfigValue{state: attr.ValueStateKnown}

	for _, tc := range []struct {
		name  string
		prior ScalingConfigValue
		cfg   *trino.AutoScalePolicy_ScalingConfig
		want  ScalingConfigValue
	}{
		{"omitted", NewScalingConfigValueNull(), nil, NewScalingConfigValueNull()},
		{"keeps empty block", empty, nil, empty},
		{"reset outside of terraform", fullScalingConfigValue(), nil, NewScalingConfigValueNull()},
		{"import", NewScalingConfigValueNull(), fullScalingConfigProto(), normalized},
		{"keeps duration format", fullScalingConfigValue(), fullScalingConfigProto(), fullScalingConfigValue()},
		{"changed outside of terraform", changed, fullScalingConfigProto(), wantChanged},
		{"partial", NewScalingConfigValueNull(), &trino.AutoScalePolicy_ScalingConfig{CpuUtilizationTarget: wrapperspb.Int64(60)}, cpuScalingConfigValue(60)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prior := autoScaleTestModel(t, 4, tc.prior)
			want := autoScaleTestModel(t, 4, tc.want)
			got, diags := workerValueFromAPI(t.Context(), &trino.WorkerConfig{
				Resources: &trino.Resources{ResourcePresetId: "c4-m16"},
				ScalePolicy: &trino.WorkerConfig_WorkerScalePolicy{
					ScaleType: &trino.WorkerConfig_WorkerScalePolicy_AutoScale{
						AutoScale: &trino.AutoScalePolicy{MaxCount: 4, ScalingConfig: tc.cfg},
					},
				},
			}, prior.Worker)
			require.False(t, diags.HasError(), "%v", diags)
			require.True(t, want.Worker.Equal(got), "want %s, got %s", want.Worker.AutoScale, got.AutoScale)
		})
	}
}

func TestDurationBetweenValidator(t *testing.T) {
	for _, tc := range []struct {
		value     types.String
		wantError bool
	}{
		{types.StringNull(), false},
		{types.StringUnknown(), false},
		{types.StringValue("1m"), false},
		{types.StringValue("3600s"), false},
		{types.StringValue("59s"), true},
		{types.StringValue("1h1s"), true},
		{types.StringValue("-10m"), true},
		{types.StringValue(""), true},
		{types.StringValue("10"), true},
	} {
		t.Run(tc.value.String(), func(t *testing.T) {
			resp := validator.StringResponse{}
			scaleDownStabilizationWindowValidator().ValidateString(t.Context(), validator.StringRequest{
				Path:        path.Root("scale_down_stabilization_window"),
				ConfigValue: tc.value,
			}, &resp)
			require.Equal(t, tc.wantError, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		})
	}
}

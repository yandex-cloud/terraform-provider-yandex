package spark_cluster

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
	spark "github.com/yandex-cloud/go-genproto/yandex/cloud/spark/v1"
)

func TestMoniumLoggingUpdate(t *testing.T) {
	ctx := t.Context()
	state := testClusterModel(ctx, false)
	plan := *state
	plan.Logging = LoggingValue{
		Monium: types.ObjectValueMust(nil, nil),
		state:  attr.ValueStateKnown,
	}

	enable, diags := BuildUpdateClusterRequest(ctx, state, &plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, []string{"logging"}, enable.GetUpdateMask().GetPaths())
	require.NotNil(t, enable.GetLogging().GetMonium())
	require.True(t, plan.Logging.Equal(loggingConfigFromAPI(enable.GetLogging())))

	disable, diags := BuildUpdateClusterRequest(ctx, &plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, []string{"logging"}, disable.GetUpdateMask().GetPaths())
	require.Nil(t, disable.GetLogging())
	require.True(t, loggingConfigFromAPI(disable.GetLogging()).IsNull())
	require.True(t, loggingConfigFromAPI(&spark.LoggingConfig{}).IsNull())
}

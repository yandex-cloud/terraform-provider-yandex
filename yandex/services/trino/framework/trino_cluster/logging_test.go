package trino_cluster

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
	logging "github.com/yandex-cloud/go-genproto/yandex/cloud/logging/v1"
	trino "github.com/yandex-cloud/go-genproto/yandex/cloud/trino/v1"
)

func TestMoniumLoggingUpdate(t *testing.T) {
	ctx := t.Context()
	state := eventListenersTestModel(t, NewEventListenersValueNull())
	state.ResourceGroupsJson = types.StringValue("{}")
	plan := state
	plan.Logging = LoggingValue{
		Monium:   types.ObjectValueMust(nil, nil),
		MinLevel: types.StringValue("WARN"),
		state:    attr.ValueStateKnown,
	}

	enable, diags := BuildUpdateClusterRequest(ctx, &state, &plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, []string{"logging"}, enable.GetUpdateMask().GetPaths())
	require.NotNil(t, enable.GetLogging().GetMonium())
	require.Equal(t, logging.LogLevel_WARN, enable.GetLogging().GetMinLevel())
	require.True(t, plan.Logging.Equal(loggingValueFromAPI(enable.GetLogging())))

	disable, diags := BuildUpdateClusterRequest(ctx, &plan, &state)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, []string{"logging"}, disable.GetUpdateMask().GetPaths())
	require.Nil(t, disable.GetLogging())
	require.True(t, loggingValueFromAPI(disable.GetLogging()).IsNull())
	require.True(t, loggingValueFromAPI(&trino.LoggingConfig{}).IsNull())
}

package trino_cluster

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestSubnetIDsUpdate(t *testing.T) {
	ctx := t.Context()
	subnets := ClusterResourceSchema(ctx).Attributes["subnet_ids"].(schema.SetAttribute)
	require.True(t, subnets.IsRequired())
	require.Empty(t, subnets.PlanModifiers)

	state := eventListenersTestModel(t, NewEventListenersValueNull())
	state.ResourceGroupsJson = types.StringValue("{}")
	plan := state
	plan.SubnetIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("new-subnet")})

	req, diags := BuildUpdateClusterRequest(ctx, &state, &plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, state.Id.ValueString(), req.GetClusterId())
	require.Equal(t, []string{"network_spec.subnet_ids"}, req.GetUpdateMask().GetPaths())
	require.Equal(t, []string{"new-subnet"}, req.GetNetworkSpec().GetSubnetIds())

	state = plan
	req, diags = BuildUpdateClusterRequest(ctx, &state, &plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Empty(t, req.GetUpdateMask().GetPaths())
	require.Empty(t, req.GetNetworkSpec().GetSubnetIds())
}

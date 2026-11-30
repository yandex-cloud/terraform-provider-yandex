package metastore_cluster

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

	state := ClusterModel{
		Id:        types.StringValue("cluster"),
		SubnetIds: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("old")}),
	}
	plan := state
	plan.SubnetIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("a"), types.StringValue("b")})

	req, diags := BuildUpdateClusterRequest(ctx, &state, &plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, "cluster", req.GetClusterId())
	require.Equal(t, []string{"network_spec.subnet_ids"}, req.GetUpdateMask().GetPaths())
	require.ElementsMatch(t, []string{"a", "b"}, req.GetNetworkSpec().GetSubnetIds())

	plan.SecurityGroupIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("sg")})
	req, diags = BuildUpdateClusterRequest(ctx, &state, &plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.ElementsMatch(t, []string{"network_spec.subnet_ids", "network_spec.security_group_ids"}, req.GetUpdateMask().GetPaths())
	require.ElementsMatch(t, []string{"a", "b"}, req.GetNetworkSpec().GetSubnetIds())
	require.Equal(t, []string{"sg"}, req.GetNetworkSpec().GetSecurityGroupIds())

	state = plan
	plan.SubnetIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("b"), types.StringValue("a")})
	req, diags = BuildUpdateClusterRequest(ctx, &state, &plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Empty(t, req.GetUpdateMask().GetPaths())
	require.Nil(t, req.GetNetworkSpec())
}

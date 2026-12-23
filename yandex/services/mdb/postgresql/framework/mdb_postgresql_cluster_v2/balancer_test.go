package mdb_postgresql_cluster_v2

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
	postgresql "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/credentials"
	"github.com/yandex-cloud/go-sdk/v2/pkg/endpoints"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/postgresql/internal/balancer"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestBalancerConfigRoundTrip(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	master, err := balancer.Port("MASTER", balancer.LocalizedRoundRobin)
	require.NoError(t, err)
	replicas, err := balancer.Port("ALL_REPLICAS_LAG", balancer.Leastconn)
	require.NoError(t, err)
	replicas.Port = wrapperspb.Int64(7432)
	replicas.MaxLag = wrapperspb.Int64(0)
	portList, d := types.ListValueFrom(ctx, balancerPortType, []balancerPort{{
		Type: types.StringValue("ALL_REPLICAS_LAG"), Policy: types.StringValue(balancer.Leastconn), MaxLag: types.Int64Value(0),
	}})
	require.False(t, d.HasError(), "%v", d)
	plan, d := types.ObjectValueFrom(ctx, balancerConfigType.AttrTypes, balancerConfig{Enabled: types.BoolValue(false), Ports: portList})
	require.False(t, d.HasError(), "%v", d)

	state := flattenBalancerConfig(ctx, plan, &postgresql.BalancerConfig{
		Enabled: wrapperspb.Bool(false), PortConfig: []*postgresql.PortConfig{master, replicas},
	}, &diags)
	require.False(t, diags.HasError(), "%v", diags)
	_, ports := balancerModel(ctx, state, &diags)
	require.Len(t, ports, 1)
	require.Equal(t, types.Int64Value(7432), ports[0].Port)
	patch, paths := balancer.ChangedConfig(expandBalancerConfig(ctx, state, &diags), expandBalancerConfig(ctx, plan, &diags))
	require.Nil(t, patch)
	require.Empty(t, paths)

	request := expandBalancerConfig(ctx, plan, &diags)
	require.False(t, diags.HasError(), "%v", diags)
	require.NotNil(t, request.GetEnabled())
	require.False(t, request.GetEnabled().GetValue())
	require.NotNil(t, request.PortConfig[0].GetMaxLag())
	require.Zero(t, request.PortConfig[0].GetMaxLag().GetValue())
	require.Nil(t, request.PortConfig[0].GetPort())
}

func TestBalancerUpdateWithClusterName(t *testing.T) {
	ctx := context.Background()
	cluster := func(enabled bool) Cluster {
		c := baseCluster
		attrs := baseConfig.Attributes()
		obj, d := types.ObjectValueFrom(ctx, balancerConfigType.AttrTypes, balancerConfig{
			Enabled: types.BoolValue(enabled), Ports: types.ListNull(balancerPortType),
		})
		require.False(t, d.HasError(), "%v", d)
		attrs["balancer_config"] = obj
		c.Config = types.ObjectValueMust(ConfigAttrTypes, attrs)
		return c
	}
	prior, plan := cluster(true), cluster(false)
	plan.Name = types.StringValue("new-name")
	req, d := prepareUpdateRequest(ctx, &prior, &plan)
	require.False(t, d.HasError(), "%v", d)
	require.Equal(t, []string{"name", "config_spec.balancer_config.enabled"}, req.UpdateMask.Paths)
	require.Equal(t, "new-name", req.Name)
	require.Equal(t, wrapperspb.Bool(false), req.GetConfigSpec().GetBalancerConfig().GetEnabled())
	require.Empty(t, req.GetConfigSpec().GetBalancerConfig().GetPortConfig())
}

func TestBalancerSavedPlan(t *testing.T) {
	ctx := context.Background()
	state := func(t *testing.T, enabled bool, lag types.Int64) tfsdk.State {
		t.Helper()
		s := maintenanceTestState(t, types.ObjectNull(maintenance.AttrTypes), maintenanceLegacy(1))
		ports := types.ListNull(balancerPortType)
		if !lag.IsNull() {
			list, d := types.ListValueFrom(ctx, balancerPortType, []balancerPort{{
				Type: types.StringValue("ALL_REPLICAS_LAG"), Policy: types.StringValue(balancer.RoundRobin), MaxLag: lag,
			}})
			require.False(t, d.HasError(), "%v", d)
			ports = list
		}
		value, d := types.ObjectValueFrom(ctx, balancerConfigType.AttrTypes, balancerConfig{Enabled: types.BoolValue(enabled), Ports: ports})
		require.False(t, d.HasError(), "%v", d)
		d = s.SetAttribute(ctx, path.Root("config").AtName("balancer_config"), value)
		require.False(t, d.HasError(), "%v", d)
		return s
	}

	port, err := balancer.Port("ALL_REPLICAS_LAG", balancer.Leastconn)
	require.NoError(t, err)
	port.MaxLag = wrapperspb.Int64(10)
	current := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{port}}
	sdk, err := ycsdk.Build(ctx,
		options.WithCredentials(credentials.NoAuthentication()),
		options.WithEndpointsResolver(endpoints.NewSingleEndpointResolver("unused.invalid:443")),
		options.WithPlaintext(),
		options.WithCustomDialOptions(grpc.WithUnaryInterceptor(func(_ context.Context, method string, _, reply any, _ *grpc.ClientConn, _ grpc.UnaryInvoker, _ ...grpc.CallOption) error {
			switch method {
			case postgresql.ClusterService_Get_FullMethodName:
				reply.(*postgresql.Cluster).Config = &postgresql.ClusterConfig{
					Version: "15", Resources: &postgresql.Resources{}, BalancerConfig: current,
				}
			case postgresql.ClusterService_ListHosts_FullMethodName:
				return nil
			default:
				return fmt.Errorf("unexpected RPC %s", method)
			}
			return nil
		})),
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sdk.Shutdown(ctx)) })
	r := &clusterResource{providerConfig: &config.Config{SDKv2: sdk}}
	apply := func(prior, plan tfsdk.State) resource.UpdateResponse {
		req := resource.UpdateRequest{State: prior, Plan: tfsdk.Plan{Schema: plan.Schema, Raw: plan.Raw}}
		resp := resource.UpdateResponse{State: prior}
		r.Update(ctx, req, &resp)
		return resp
	}
	t.Run("enabled already applied", func(t *testing.T) {
		resp := apply(state(t, false, types.Int64Null()), state(t, true, types.Int64Null()))
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		var enabled types.Bool
		d := resp.State.GetAttribute(ctx, path.Root("config").AtName("balancer_config").AtName("enabled"), &enabled)
		require.False(t, d.HasError(), "%v", d)
		require.Equal(t, types.BoolValue(true), enabled)
	})
	t.Run("policy changed before lag update", func(t *testing.T) {
		resp := apply(state(t, true, types.Int64Value(10)), state(t, true, types.Int64Value(20)))
		require.True(t, resp.Diagnostics.HasError())
		detail := resp.Diagnostics.Errors()[0].Detail()
		require.Contains(t, detail, "ALL_REPLICAS_LAG")
		require.Contains(t, detail, balancer.RoundRobin)
		require.Contains(t, detail, "terraform plan")
	})
}

func TestBalancerConfigReadPorts(t *testing.T) {
	ctx := context.Background()
	master, err := balancer.Port("MASTER", balancer.LocalizedRoundRobin)
	require.NoError(t, err)
	master.Port = wrapperspb.Int64(6432)

	for _, tc := range []struct {
		name    string
		prior   types.List
		api     *postgresql.BalancerConfig
		wantLen int
		want    types.Int64
	}{
		{
			name: "import hydrates all API ports", prior: types.ListNull(balancerPortType),
			api:     &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{master}},
			wantLen: 1, want: types.Int64Value(6432),
		},
		{
			name: "explicit empty list stays empty", prior: types.ListValueMust(balancerPortType, nil),
			api: &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{master}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prior, d := types.ObjectValueFrom(ctx, balancerConfigType.AttrTypes, balancerConfig{Ports: tc.prior})
			require.False(t, d.HasError(), "%v", d)
			var diags diag.Diagnostics
			obj := flattenBalancerConfig(ctx, prior, tc.api, &diags)
			config, ports := balancerModel(ctx, obj, &diags)
			require.False(t, config.Ports.IsNull())
			require.False(t, diags.HasError(), "%v", diags)
			require.Len(t, ports, tc.wantLen)
			if tc.wantLen > 0 {
				require.Equal(t, tc.want, ports[0].Port)
			}
		})
	}
}

func TestBalancerDisabledPorts(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics
	api := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false)}
	ports, d := types.ListValueFrom(ctx, balancerPortType, []balancerPort{
		{Type: types.StringValue("ALL_REPLICAS"), Policy: types.StringValue(balancer.LocalizedRoundRobin)},
		{Type: types.StringValue("MASTER"), Policy: types.StringValue(balancer.LocalizedRoundRobin)},
	})
	require.False(t, d.HasError(), "%v", d)
	plan, d := types.ObjectValueFrom(ctx, balancerConfigType.AttrTypes, balancerConfig{Enabled: types.BoolValue(false), Ports: ports})
	require.False(t, d.HasError(), "%v", d)
	state := flattenBalancerConfig(ctx, plan, api, &diags)
	require.False(t, diags.HasError(), "%v", diags)
	require.True(t, plan.Equal(state), "got %s", state)
	require.True(t, state.Equal(flattenBalancerConfig(ctx, state, api, &diags)))
	require.False(t, diags.HasError(), "%v", diags)
}

func TestBalancerRefreshAfterEnablingOutsideTerraform(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics
	state := flattenBalancerConfig(ctx, types.ObjectNull(balancerConfigType.AttrTypes),
		&postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false)}, &diags)
	config, _ := balancerModel(ctx, state, &diags)
	require.True(t, config.Ports.IsNull())

	port, err := balancer.Port("MASTER", balancer.Leastconn)
	require.NoError(t, err)
	state = flattenBalancerConfig(ctx, state, &postgresql.BalancerConfig{
		Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{port},
	}, &diags)
	_, ports := balancerModel(ctx, state, &diags)
	require.False(t, diags.HasError(), "%v", diags)
	require.Len(t, ports, 1)
	require.Equal(t, types.StringValue(balancer.Leastconn), ports[0].Policy)
}

func TestBalancerPortTypeValidation(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name      string
		second    types.String
		duplicate bool
	}{
		{"duplicate", types.StringValue("MASTER"), true},
		{"unknown", types.StringUnknown(), false},
		{"distinct", types.StringValue("ALL_REPLICAS"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ports, d := types.ListValueFrom(ctx, balancerPortType, []balancerPort{
				{Type: types.StringValue("MASTER"), Policy: types.StringValue(balancer.RoundRobin)},
				{Type: tc.second, Policy: types.StringUnknown()},
			})
			require.False(t, d.HasError(), "%v", d)
			value, d := types.ObjectValueFrom(ctx, balancerConfigType.AttrTypes, balancerConfig{Ports: ports})
			require.False(t, d.HasError(), "%v", d)
			state := maintenanceTestState(t, types.ObjectNull(maintenance.AttrTypes), maintenanceLegacy(1))
			d = state.SetAttribute(ctx, path.Root("config").AtName("balancer_config"), value)
			require.False(t, d.HasError(), "%v", d)
			var resp resource.ValidateConfigResponse
			(&clusterResource{}).ValidateConfig(ctx, resource.ValidateConfigRequest{
				Config: tfsdk.Config{Raw: state.Raw, Schema: state.Schema},
			}, &resp)
			require.Equal(t, tc.duplicate, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
			if tc.duplicate {
				require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "duplicate PostgreSQL balancer port type")
			}
		})
	}
}

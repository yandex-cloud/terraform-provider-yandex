package balancer

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestChangedConfig(t *testing.T) {
	master, err := Port("MASTER", RoundRobin)
	require.NoError(t, err)
	replicas, err := Port("ALL_REPLICAS_LAG", Leastconn)
	require.NoError(t, err)
	replicas.MaxLag = wrapperspb.Int64(10)
	prior := &postgresql.BalancerConfig{
		Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{master, replicas},
	}
	changedPolicy, err := Port("ALL_REPLICAS_LAG", RoundRobin)
	require.NoError(t, err)
	changedPolicy.MaxLag = wrapperspb.Int64(10)
	changedPolicy.Port = wrapperspb.Int64(7432)
	policyOnly, err := Port("ALL_REPLICAS_LAG", RoundRobin)
	require.NoError(t, err)
	reset, err := Port("ALL_REPLICAS_LAG", Leastconn)
	require.NoError(t, err)
	reset.MaxLag = wrapperspb.Int64(0)

	for _, tc := range []struct {
		name   string
		target *postgresql.BalancerConfig
		want   *postgresql.BalancerConfig
		paths  []string
	}{
		{
			name:   "flag only",
			target: &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false), PortConfig: prior.PortConfig},
			want:   &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false)},
			paths:  []string{"config_spec.balancer_config.enabled"},
		},
		{
			name:   "policy omits unchanged lag, assigned port, other ports and enabled",
			target: &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{changedPolicy, master}},
			want:   &postgresql.BalancerConfig{PortConfig: []*postgresql.PortConfig{policyOnly}},
			paths:  []string{"config_spec.balancer_config.port_config"},
		},
		{
			name:   "lag reset omits unchanged policy until reconciliation",
			target: &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false), PortConfig: []*postgresql.PortConfig{reset}},
			want: &postgresql.BalancerConfig{
				Enabled:    wrapperspb.Bool(false),
				PortConfig: []*postgresql.PortConfig{{PortType: reset.PortType, MaxLag: wrapperspb.Int64(0)}},
			},
			paths: []string{"config_spec.balancer_config.enabled", "config_spec.balancer_config.port_config"},
		},
		{
			name:   "reordered ports",
			target: &postgresql.BalancerConfig{PortConfig: []*postgresql.PortConfig{replicas, master}},
		},
		{
			name:   "stop managing a port",
			target: &postgresql.BalancerConfig{PortConfig: []*postgresql.PortConfig{master}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch, paths := ChangedConfig(prior, tc.target)
			require.Equal(t, tc.paths, paths)
			require.True(t, proto.Equal(tc.want, patch), "want %v, got %v", tc.want, patch)
		})
	}
}

func TestReconcileUpdate(t *testing.T) {
	master, err := Port("MASTER", RoundRobin)
	require.NoError(t, err)
	replicas, err := Port("ALL_REPLICAS", Leastconn)
	require.NoError(t, err)
	prior := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{master}}
	target := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{master, replicas}}
	patch, paths := ChangedConfig(prior, target)
	req := &postgresql.UpdateClusterRequest{
		ConfigSpec: &postgresql.ConfigSpec{BalancerConfig: patch},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: append([]string{"name"}, paths...)},
	}
	// The API has the newly managed port and the flag changed since plan.
	current := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false), PortConfig: target.PortConfig}
	require.NoError(t, ReconcileUpdate(req, current))
	require.Equal(t, []string{"name"}, req.UpdateMask.Paths)
	require.Nil(t, req.ConfigSpec.BalancerConfig)

	changed, err := Port("MASTER", Leastconn)
	require.NoError(t, err)
	target.PortConfig = []*postgresql.PortConfig{changed, replicas}
	req.ConfigSpec.BalancerConfig, req.UpdateMask.Paths = ChangedConfig(prior, target)
	require.NoError(t, ReconcileUpdate(req, current))
	require.Equal(t, []string{"config_spec.balancer_config.port_config"}, req.UpdateMask.Paths)
	require.Nil(t, req.ConfigSpec.BalancerConfig.Enabled)
	require.Len(t, req.ConfigSpec.BalancerConfig.PortConfig, 1)
	require.True(t, proto.Equal(changed, req.ConfigSpec.BalancerConfig.PortConfig[0]))
}

func TestReconcileDisabledBalancer(t *testing.T) {
	master, err := Port("MASTER", LocalizedRoundRobin)
	require.NoError(t, err)
	changed, err := Port("ALL_REPLICAS", Leastconn)
	require.NoError(t, err)
	zero, err := Port("ALL_REPLICAS_LAG", LocalizedRoundRobin)
	require.NoError(t, err)
	zero.MaxLag = wrapperspb.Int64(0)
	current := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false)}

	req := &postgresql.UpdateClusterRequest{
		ConfigSpec: &postgresql.ConfigSpec{BalancerConfig: &postgresql.BalancerConfig{
			PortConfig: []*postgresql.PortConfig{master, changed, zero},
		}},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{portsPath}},
	}
	require.NoError(t, ReconcileUpdate(req, current))
	require.Equal(t, []string{portsPath}, req.UpdateMask.Paths)
	want := &postgresql.BalancerConfig{PortConfig: []*postgresql.PortConfig{changed, zero}}
	require.True(t, proto.Equal(want, req.ConfigSpec.BalancerConfig), "got %v", req.ConfigSpec.BalancerConfig)
	require.Empty(t, current.GetPortConfig())
}

func TestPortsForStateUsesAPIPorts(t *testing.T) {
	master, err := Port("MASTER", Leastconn)
	require.NoError(t, err)
	selected := []string{"MASTER", "ALL_REPLICAS"}
	api := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(true)}
	require.Empty(t, PortsForState(api, selected))
	api.Enabled = wrapperspb.Bool(false)
	require.Empty(t, PortsForState(api, nil))
	require.Empty(t, PortsForState(api, []string{}))
	api.PortConfig = []*postgresql.PortConfig{master}
	require.Equal(t, api.PortConfig, PortsForState(api, selected))
}

func TestReconcileLagChange(t *testing.T) {
	config := func(policy string, lag int64) *postgresql.BalancerConfig {
		port, err := Port("ALL_REPLICAS_LAG", policy)
		require.NoError(t, err)
		port.MaxLag = wrapperspb.Int64(lag)
		return &postgresql.BalancerConfig{PortConfig: []*postgresql.PortConfig{port}}
	}
	prior := config(RoundRobin, 10)
	for _, tc := range []struct {
		name        string
		plan        *postgresql.BalancerConfig
		current     *postgresql.BalancerConfig
		want        *postgresql.BalancerConfig
		stalePolicy bool
	}{
		{"policy changed after plan", config(RoundRobin, 20), config(Leastconn, 10), config(Leastconn, 20), true},
		{"lag already updated with different policy", config(RoundRobin, 20), config(Leastconn, 20), nil, true},
		{"lag already updated", config(RoundRobin, 20), config(RoundRobin, 20), nil, false},
		{"reset lag", config(RoundRobin, 0), prior, config(RoundRobin, 0), false},
		{"planned policy change", config(Leastconn, 20), config(LocalizedRoundRobin, 10), config(Leastconn, 20), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch, paths := ChangedConfig(prior, tc.plan)
			req := &postgresql.UpdateClusterRequest{
				ConfigSpec: &postgresql.ConfigSpec{BalancerConfig: patch},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
			}
			plannedReq := proto.Clone(req).(*postgresql.UpdateClusterRequest)
			err := ReconcilePlannedUpdate(plannedReq, tc.current, tc.plan)
			if tc.stalePolicy {
				require.ErrorContains(t, err, "terraform plan")
			} else {
				require.NoError(t, err)
				require.True(t, proto.Equal(tc.want, plannedReq.ConfigSpec.BalancerConfig), "got %v", plannedReq.ConfigSpec.BalancerConfig)
			}
			require.NoError(t, ReconcileUpdate(req, tc.current))
			require.True(t, proto.Equal(tc.want, req.ConfigSpec.BalancerConfig), "got %v", req.ConfigSpec.BalancerConfig)
			require.Equal(t, tc.want != nil, len(req.UpdateMask.Paths) > 0)
		})
	}
	t.Run("missing current policy", func(t *testing.T) {
		patch, paths := ChangedConfig(prior, config(RoundRobin, 20))
		req := &postgresql.UpdateClusterRequest{
			ConfigSpec: &postgresql.ConfigSpec{BalancerConfig: patch},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
		}
		require.ErrorContains(t, ReconcileUpdate(req, nil), "ALL_REPLICAS_LAG")
	})
}

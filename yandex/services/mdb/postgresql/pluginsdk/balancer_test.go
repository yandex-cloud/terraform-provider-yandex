package pluginsdk

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	ctyjson "github.com/hashicorp/go-cty/cty/json"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
	postgresql "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/postgresql/internal/balancer"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func pgBalancerTestResource() *schema.Resource {
	production := ResourceYandexMDBPostgreSQLCluster()
	config := *production.Schema["config"]
	configFields := config.Elem.(*schema.Resource).Schema
	config.Elem = &schema.Resource{Schema: map[string]*schema.Schema{
		"balancer_config": configFields["balancer_config"],
	}}
	return &schema.Resource{
		CustomizeDiff: production.CustomizeDiff,
		Schema: map[string]*schema.Schema{
			"name":   production.Schema["name"],
			"config": &config,
		},
	}
}

func TestPGBalancerConfigApply(t *testing.T) {
	master, err := balancer.Port("MASTER", balancer.LocalizedRoundRobin)
	require.NoError(t, err)
	master.Port = wrapperspb.Int64(6432)
	masterConfig := map[string]any{"port_type": "MASTER", "balancing_policy": balancer.LocalizedRoundRobin}
	replicaConfig := map[string]any{"port_type": "ALL_REPLICAS_LAG", "balancing_policy": balancer.RoundRobin}

	for _, tc := range []struct {
		name      string
		enabled   bool
		ignore    bool
		priorLag  *wrapperspb.Int64Value
		ports     []any
		wantWrite bool
	}{
		{
			name:     "explicit false and zero",
			priorLag: wrapperspb.Int64(10),
			ports: []any{map[string]any{
				"port_type": "ALL_REPLICAS_LAG", "balancing_policy": balancer.RoundRobin, "max_lag": 0,
			}},
			wantWrite: true,
		},
		{
			name: "ignored enabled and lag while policy changes", ignore: true,
			ports:     []any{map[string]any{"port_type": "ALL_REPLICAS_LAG", "balancing_policy": balancer.Leastconn, "max_lag": 10}},
			wantWrite: true,
		},
		{
			name: "reordered ports", enabled: true,
			ports: []any{replicaConfig, masterConfig},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replicas, err := balancer.Port("ALL_REPLICAS_LAG", balancer.RoundRobin)
			require.NoError(t, err)
			replicas.Port = wrapperspb.Int64(7432)
			replicas.MaxLag = tc.priorLag
			api := &postgresql.BalancerConfig{
				Enabled: wrapperspb.Bool(true), PortConfig: []*postgresql.PortConfig{master, replicas},
			}
			r := pgBalancerTestResource()
			r.Read = func(d *schema.ResourceData, _ any) error {
				if err := d.Set("name", "pg-test"); err != nil {
					return err
				}
				return d.Set("config", []any{map[string]any{"balancer_config": flattenPGBalancerConfig(api, pgBalancerPortTypes(d))}})
			}
			calls := 0
			r.Update = func(d *schema.ResourceData, _ any) error {
				calls++
				request, err := expandPGBalancerConfig(d)
				require.NoError(t, err)
				patch, paths, err := changedPGBalancerConfig(d, request)
				require.NoError(t, err)
				require.Equal(t, tc.wantWrite, patch != nil)
				if tc.ignore {
					require.Equal(t, []string{"config_spec.balancer_config.port_config"}, paths)
					require.Nil(t, patch.Enabled)
					require.Len(t, patch.PortConfig, 1)
					require.Nil(t, patch.PortConfig[0].MaxLag)
				}
				require.NotNil(t, request.GetEnabled())
				require.Equal(t, tc.enabled || tc.ignore, request.GetEnabled().GetValue())
				for _, port := range request.GetPortConfig() {
					require.Nil(t, port.GetPort())
				}
				if tc.name == "explicit false and zero" {
					require.Equal(t, []string{"config_spec.balancer_config.enabled", "config_spec.balancer_config.port_config"}, paths)
					require.NotNil(t, patch.GetEnabled())
					require.False(t, patch.GetEnabled().GetValue())
					require.Len(t, patch.GetPortConfig(), 1)
					require.NotNil(t, patch.GetPortConfig()[0].GetMaxLag())
					port := request.GetPortConfig()[0]
					require.NotNil(t, port.GetMaxLag())
					require.Zero(t, port.GetMaxLag().GetValue())
					api.Enabled = request.Enabled
					api.PortConfig = []*postgresql.PortConfig{master, {
						PortType: replicas.PortType, Port: replicas.Port, MaxLag: port.MaxLag, BalancingPolicy: replicas.BalancingPolicy,
					}}
				}
				return r.Read(d, nil)
			}

			state := pgPoolerTestRefresh(t, r, &terraform.InstanceState{ID: "pg"})
			require.Equal(t, "6432", state.Attributes["config.0.balancer_config.0.port_config.0.port"])
			require.Equal(t, "7432", state.Attributes["config.0.balancer_config.0.port_config.1.port"])

			block := map[string]any{"enabled": tc.enabled, "port_config": tc.ports}
			input := map[string]any{"name": "pg-test", "config": []any{map[string]any{"balancer_config": []any{block}}}}
			raw := pgBalancerTestConfigValue(t, r, input)
			block["enabled"] = tc.enabled || tc.ignore
			if tc.ignore {
				block["port_config"] = []any{map[string]any{
					"port_type": "ALL_REPLICAS_LAG", "balancing_policy": balancer.Leastconn, "max_lag": 0,
				}}
			}
			planned := pgBalancerTestConfigValue(t, r, input)
			prior, err := state.AttrsAsObjectValue(r.CoreConfigSchema().ImpliedType())
			require.NoError(t, err)
			diff, err := schema.DiffFromValues(context.Background(), prior, planned, raw, r)
			require.NoError(t, err)
			require.NotNil(t, diff)
			applied, diags := r.Apply(context.Background(), state, diff, nil)
			require.False(t, diags.HasError(), "%v", diags)
			require.Equal(t, 1, calls)
			if tc.name == "explicit false and zero" {
				applied = pgPoolerTestRefresh(t, r, applied)
				require.Equal(t, "7432", applied.Attributes["config.0.balancer_config.0.port_config.0.port"])
				next := pgPoolerTestPlan(t, r, applied, input)
				require.True(t, next == nil || next.Empty(), "unexpected second plan: %#v", next)
			}
		})
	}
}

func TestPGBalancerDisabledPorts(t *testing.T) {
	ctx := context.Background()
	api := &postgresql.BalancerConfig{Enabled: wrapperspb.Bool(false)}
	r := pgBalancerTestResource()
	r.Read = func(d *schema.ResourceData, _ any) error {
		if err := d.Set("name", "pg-test"); err != nil {
			return err
		}
		return d.Set("config", []any{map[string]any{"balancer_config": flattenPGBalancerConfig(api, pgBalancerPortTypes(d))}})
	}
	r.Update = func(d *schema.ResourceData, _ any) error {
		target, err := expandPGBalancerConfig(d)
		require.NoError(t, err)
		patch, paths, err := changedPGBalancerConfig(d, target)
		require.NoError(t, err)
		req := &postgresql.UpdateClusterRequest{
			ConfigSpec: &postgresql.ConfigSpec{BalancerConfig: patch},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
		}
		require.NoError(t, balancer.ReconcileUpdate(req, api))
		require.Empty(t, req.UpdateMask.Paths)
		return r.Read(d, nil)
	}

	state := pgPoolerTestRefresh(t, r, &terraform.InstanceState{ID: "pg"})
	require.Equal(t, "0", state.Attributes[pgBalancerPortsPath+".#"])
	var ports []any
	for i, portType := range []string{"MASTER", "ALL_REPLICAS"} {
		ports = append(ports, map[string]any{"port_type": portType, "balancing_policy": balancer.LocalizedRoundRobin})
		block := map[string]any{"enabled": false, "port_config": ports}
		input := map[string]any{"name": "pg-test", "config": []any{map[string]any{"balancer_config": []any{block}}}}
		raw := pgBalancerTestConfigValue(t, r, input)
		prior, err := state.AttrsAsObjectValue(r.CoreConfigSchema().ImpliedType())
		require.NoError(t, err)
		plan := pgPoolerTestPlan(t, r, state, input)
		require.NotNil(t, plan)
		planned, err := plan.ApplyToValue(prior, r.CoreConfigSchema())
		require.NoError(t, err)
		diff, err := schema.DiffFromValues(ctx, prior, planned, raw, r)
		require.NoError(t, err)
		require.NotNil(t, diff)
		applied, diags := r.Apply(ctx, state, diff, nil)
		require.False(t, diags.HasError(), "%v", diags)
		state = pgPoolerTestRefresh(t, r, applied)
		require.Equal(t, portType, state.Attributes[pgBalancerPortsPath+"."+strconv.Itoa(i)+".port_type"])
		next := pgPoolerTestPlan(t, r, state, input)
		require.True(t, next == nil || next.Empty(), "unexpected second plan: %#v", next)
	}
}

func pgBalancerTestConfigValue(t *testing.T, r *schema.Resource, input map[string]any) cty.Value {
	t.Helper()
	encoded, err := json.Marshal(input)
	require.NoError(t, err)
	value, err := ctyjson.Unmarshal(encoded, r.CoreConfigSchema().ImpliedType())
	require.NoError(t, err)
	return value
}

func TestPGBalancerPortDiff(t *testing.T) {
	r := pgBalancerTestResource()
	config := func(ports ...any) map[string]any {
		block := map[string]any{"enabled": true, "port_config": ports}
		return map[string]any{"name": "pg-test", "config": []any{map[string]any{"balancer_config": []any{block}}}}
	}
	port := map[string]any{"port_type": "ALL_REPLICAS", "balancing_policy": balancer.RoundRobin}
	ctx := context.Background()
	t.Run("rename with unchanged zero lag", func(t *testing.T) {
		input := config(map[string]any{
			"port_type": "ALL_REPLICAS_LAG", "balancing_policy": balancer.RoundRobin, "max_lag": 0,
		})
		prior := pgBalancerTestConfigValue(t, r, input)
		input["name"] = "new-name"
		planned := pgBalancerTestConfigValue(t, r, input)
		diff, err := schema.DiffFromValues(ctx, prior, planned, planned, r)
		require.NoError(t, err)
		called := false
		r.Update = func(d *schema.ResourceData, _ any) error {
			called = true
			target, err := expandPGBalancerConfig(d)
			require.NoError(t, err)
			patch, paths, err := changedPGBalancerConfig(d, target)
			require.NoError(t, err)
			require.Nil(t, patch)
			require.Empty(t, paths)
			return nil
		}
		_, diags := r.Apply(ctx, &terraform.InstanceState{ID: "pg"}, diff, nil)
		require.False(t, diags.HasError(), "%v", diags)
		require.True(t, called)
	})

	t.Run("duplicate rejected during plan", func(t *testing.T) {
		input := config(port, port)
		raw := pgBalancerTestConfigValue(t, r, input)
		state := &terraform.InstanceState{RawConfig: raw}
		_, err := r.Diff(ctx, state, terraform.NewResourceConfigShimmed(raw, r.CoreConfigSchema()), nil)
		require.ErrorContains(t, err, "duplicate PostgreSQL balancer port type")
	})

	t.Run("invalid state aborts update", func(t *testing.T) {
		prior := pgBalancerTestConfigValue(t, r, config(map[string]any{
			"port_type": "ALL_REPLICAS", "balancing_policy": "UNKNOWN",
		}))
		planned := pgBalancerTestConfigValue(t, r, config(port))
		diff, err := schema.DiffFromValues(ctx, prior, planned, planned, r)
		require.NoError(t, err)
		r.Update = func(d *schema.ResourceData, _ any) error {
			target, err := expandPGBalancerConfig(d)
			require.NoError(t, err)
			_, _, err = changedPGBalancerConfig(d, target)
			return err
		}
		_, diags := r.Apply(ctx, &terraform.InstanceState{ID: "pg"}, diff, nil)
		require.True(t, diags.HasError())
		require.Contains(t, diags[0].Summary, "config.balancer_config")
		require.Contains(t, diags[0].Summary, "unsupported balancing policy")
	})

	t.Run("switch port type without carrying over lag", func(t *testing.T) {
		state := &terraform.InstanceState{ID: "pg", Attributes: map[string]string{
			"name":     "pg-test",
			"config.#": "1", pgBalancerConfigPath + ".#": "1", pgBalancerConfigPath + ".0.enabled": "true",
			pgBalancerPortsPath + ".#": "1", pgBalancerPortsPath + ".0.port_type": "ALL_REPLICAS_LAG",
			pgBalancerPortsPath + ".0.balancing_policy": balancer.RoundRobin, pgBalancerPortsPath + ".0.max_lag": "10",
			pgBalancerPortsPath + ".0.port": "7432",
		}}
		diff := pgPoolerTestPlan(t, r, state, config(port))
		require.NotNil(t, diff)
		raw := pgBalancerTestConfigValue(t, r, config(port))
		prior, err := state.AttrsAsObjectValue(r.CoreConfigSchema().ImpliedType())
		require.NoError(t, err)
		planned, err := diff.ApplyToValue(prior, r.CoreConfigSchema())
		require.NoError(t, err)
		saved, err := schema.DiffFromValues(ctx, prior, planned, raw, r)
		require.NoError(t, err)
		var target *postgresql.BalancerConfig
		r.Update = func(d *schema.ResourceData, _ any) error {
			var err error
			target, err = expandPGBalancerConfig(d)
			return err
		}
		_, diags := r.Apply(ctx, state, saved, nil)
		require.False(t, diags.HasError(), "%v", diags)
		require.Len(t, target.GetPortConfig(), 1)
		require.Nil(t, target.PortConfig[0].MaxLag)
	})
}

package pluginsdk

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	clusterResourceType = "yandex_mdb_mongodb_cluster"
	chainingAttribute   = "chaining_allowed"
)

var chainingPaths = map[string]cty.Path{
	"mongod":   cty.GetAttrPath("cluster_config").IndexInt(0).GetAttr("mongod").IndexInt(0).GetAttr(chainingAttribute),
	"mongocfg": cty.GetAttrPath("cluster_config").IndexInt(0).GetAttr("mongocfg").IndexInt(0).GetAttr(chainingAttribute),
}

type chainingValues map[string]cty.Value
type chainingValuesKey struct{}

// setClusterConfig retains API field presence for the protocol response. The
// legacy SDK otherwise serializes omitted nested Boolean fields as false.
func setClusterConfig(ctx context.Context, data *schema.ResourceData, config []map[string]interface{}) error {
	if err := data.Set("cluster_config", config); err != nil {
		return err
	}
	if values, ok := ctx.Value(chainingValuesKey{}).(chainingValues); ok && len(config) > 0 {
		for daemon := range chainingPaths {
			values[daemon] = cty.NullVal(cty.Bool)
			if blocks, ok := config[0][daemon].([]map[string]interface{}); ok && len(blocks) > 0 {
				if value, ok := blocks[0][chainingAttribute].(bool); ok {
					values[daemon] = cty.BoolVal(value)
				}
			}
		}
	}
	return nil
}

// preserveChainingAllowed restores nullable chaining overrides at the protocol
// boundary without changing how the SDK handles other resource fields.
func preserveChainingAllowed(server tfprotov5.ProviderServer, resource *schema.Resource) tfprotov5.ProviderServer {
	return &chainingAllowedServer{ProviderServer: server, stateType: resource.CoreConfigSchema().ImpliedType()}
}

type chainingAllowedServer struct {
	tfprotov5.ProviderServer
	stateType cty.Type
}

func (s *chainingAllowedServer) PlanResourceChange(ctx context.Context, req *tfprotov5.PlanResourceChangeRequest) (*tfprotov5.PlanResourceChangeResponse, error) {
	resp, err := s.ProviderServer.PlanResourceChange(ctx, req)
	if err != nil || req.TypeName != clusterResourceType || resp.PlannedState == nil || resp.Deferred != nil {
		return resp, err
	}
	proposed, err := msgpack.Unmarshal(req.ProposedNewState.MsgPack, s.stateType)
	if err != nil {
		return nil, fmt.Errorf("decode proposed MongoDB state: %w", err)
	}
	if proposed.IsNull() {
		return resp, nil
	}
	prior, err := msgpack.Unmarshal(req.PriorState.MsgPack, s.stateType)
	if err != nil {
		return nil, fmt.Errorf("decode prior MongoDB state: %w", err)
	}
	values := make(chainingValues, len(chainingPaths))
	for daemon := range chainingPaths {
		// Use Terraform's proposal so lifecycle ignore_changes is respected.
		value, present := chainingValue(proposed, daemon)
		if !present {
			// The SDK retains the existing optional/computed daemon block
			// when it is entirely omitted from configuration.
			value, _ = chainingValue(prior, daemon)
		}
		values[daemon] = value
	}
	resp.PlannedState, err = s.restoreValues(resp.PlannedState, values)
	return resp, err
}

func (s *chainingAllowedServer) ReadResource(ctx context.Context, req *tfprotov5.ReadResourceRequest) (*tfprotov5.ReadResourceResponse, error) {
	if req.TypeName != clusterResourceType {
		return s.ProviderServer.ReadResource(ctx, req)
	}
	values := make(chainingValues, len(chainingPaths))
	resp, err := s.ProviderServer.ReadResource(context.WithValue(ctx, chainingValuesKey{}, values), req)
	if err == nil {
		resp.NewState, err = s.restoreValues(resp.NewState, values)
	}
	return resp, err
}

func (s *chainingAllowedServer) ApplyResourceChange(ctx context.Context, req *tfprotov5.ApplyResourceChangeRequest) (*tfprotov5.ApplyResourceChangeResponse, error) {
	if req.TypeName != clusterResourceType {
		return s.ProviderServer.ApplyResourceChange(ctx, req)
	}
	values := make(chainingValues, len(chainingPaths))
	resp, err := s.ProviderServer.ApplyResourceChange(context.WithValue(ctx, chainingValuesKey{}, values), req)
	if err == nil {
		resp.NewState, err = s.restoreValues(resp.NewState, values)
	}
	return resp, err
}

func (s *chainingAllowedServer) ImportResourceState(ctx context.Context, req *tfprotov5.ImportResourceStateRequest) (*tfprotov5.ImportResourceStateResponse, error) {
	if req.TypeName != clusterResourceType {
		return s.ProviderServer.ImportResourceState(ctx, req)
	}
	values := make(chainingValues, len(chainingPaths))
	resp, err := s.ProviderServer.ImportResourceState(context.WithValue(ctx, chainingValuesKey{}, values), req)
	if err != nil {
		return resp, err
	}
	for _, imported := range resp.ImportedResources {
		if imported.TypeName == clusterResourceType {
			imported.State, err = s.restoreValues(imported.State, values)
			if err != nil {
				return resp, err
			}
		}
	}
	return resp, nil
}

func (s *chainingAllowedServer) restoreValues(state *tfprotov5.DynamicValue, values chainingValues) (*tfprotov5.DynamicValue, error) {
	if state == nil || len(values) == 0 {
		return state, nil
	}
	value, err := msgpack.Unmarshal(state.MsgPack, s.stateType)
	if err != nil {
		return nil, fmt.Errorf("decode MongoDB state: %w", err)
	}
	value, err = cty.Transform(value, func(path cty.Path, current cty.Value) (cty.Value, error) {
		for daemon, override := range values {
			if path.Equals(chainingPaths[daemon]) {
				return override, nil
			}
		}
		return current, nil
	})
	if err != nil {
		return nil, fmt.Errorf("restore MongoDB chaining override: %w", err)
	}
	data, err := msgpack.Marshal(value, s.stateType)
	if err != nil {
		return nil, fmt.Errorf("encode MongoDB state: %w", err)
	}
	return &tfprotov5.DynamicValue{MsgPack: data}, nil
}

// chainingValue returns the leaf and whether its enclosing daemon block is
// present (or unknown). A null leaf in a present block removes the override.
func chainingValue(state cty.Value, daemon string) (cty.Value, bool) {
	path, ok := chainingPaths[daemon]
	if !ok {
		return cty.NullVal(cty.Bool), false
	}
	value, err := path.Apply(state)
	if err != nil {
		return cty.NullVal(cty.Bool), false
	}
	return value, true
}

func expandChainingAllowed(data *schema.ResourceData, daemon string) *wrapperspb.BoolValue {
	for _, raw := range []cty.Value{data.GetRawPlan(), data.GetRawConfig()} {
		if raw == cty.NilVal || raw.IsNull() {
			continue
		}
		value, _ := chainingValue(raw, daemon)
		if value.IsKnown() {
			if value.IsNull() {
				return nil
			}
			return wrapperspb.Bool(value.True())
		}
	}
	if value, ok := data.GetOk("cluster_config.0." + daemon + ".0." + chainingAttribute); ok {
		return wrapperspb.Bool(value.(bool))
	}
	return nil
}

func mongodbConfigHasChange(data *schema.ResourceData, path string) bool {
	if daemon, ok := strings.CutPrefix(path, "cluster_config.0."); ok {
		if daemon, ok := strings.CutSuffix(daemon, ".0."+chainingAttribute); ok {
			state, plan := data.GetRawState(), data.GetRawPlan()
			if state != cty.NilVal && !state.IsNull() && plan != cty.NilVal && !plan.IsNull() {
				before, _ := chainingValue(state, daemon)
				after, _ := chainingValue(plan, daemon)
				if before.IsKnown() && after.IsKnown() {
					return !before.RawEquals(after)
				}
			}
		}
	}
	return data.HasChange(path)
}

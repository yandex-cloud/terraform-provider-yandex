package pluginsdk

import (
	"context"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/mongodb/v1"
	mongo_config "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/mongodb/v1/config"
	pluginsdkprovider "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/pluginsdk"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestMongodbChainingAllowedOmitted(t *testing.T) {
	const version = "6.0"
	resource := ResourceYandexMDBMongodbCluster()
	block := resource.CoreConfigSchema()
	valueType := block.ImpliedType()

	// A sibling setting keeps the mongocfg block in state even though the
	// service has no user override for chaining_allowed.
	serviceConfig := &mongodb.ClusterConfig{
		MongodbConfig: &mongodb.Mongodb{
			Mongocfg: &mongodb.Mongodb_MongoCfg{
				Config: &mongo_config.MongoCfgConfigSet{
					UserConfig: &mongo_config.MongoCfgConfig{
						Net: &mongo_config.MongoCfgConfig_Network{MaxIncomingConnections: wrapperspb.Int64(1024)},
					},
				},
			},
		},
	}
	resource.ReadContext = func(ctx context.Context, data *schema.ResourceData, _ interface{}) diag.Diagnostics {
		mongocfg, err := GetMongodbSpecHelper().FlattenMongocfg(serviceConfig, data)
		if err != nil {
			return diag.FromErr(err)
		}
		return diag.FromErr(setClusterConfig(ctx, data, []map[string]interface{}{{
			"version":  version,
			"mongocfg": mongocfg,
		}}))
	}

	var appliedOverride *wrapperspb.BoolValue
	var appliedMask []string
	resource.UpdateContext = func(ctx context.Context, data *schema.ResourceData, meta interface{}) diag.Diagnostics {
		appliedOverride = expandChainingAllowed(data, "mongocfg")
		appliedMask = GetMongodbSpecHelper().GetUpdateMask(data)
		serviceConfig.MongodbConfig.Mongocfg.Config.UserConfig.ChainingAllowed = appliedOverride
		return resource.ReadContext(ctx, data, meta)
	}
	provider := &schema.Provider{
		ResourcesMap: map[string]*schema.Resource{clusterResourceType: resource},
	}
	server := pluginsdkprovider.NewServer(provider)
	encode := func(t *testing.T, fields map[string]interface{}) *tfprotov5.DynamicValue {
		t.Helper()
		value, err := schema.JSONMapToStateValue(fields, block)
		require.NoError(t, err)
		data, err := msgpack.Marshal(value, valueType)
		require.NoError(t, err)
		return &tfprotov5.DynamicValue{MsgPack: data}
	}
	decode := func(t *testing.T, diagnostics []*tfprotov5.Diagnostic, value *tfprotov5.DynamicValue) cty.Value {
		t.Helper()
		for _, diagnostic := range diagnostics {
			require.NotEqual(t, tfprotov5.DiagnosticSeverityError, diagnostic.Severity, "%s: %s", diagnostic.Summary, diagnostic.Detail)
		}
		require.NotNil(t, value)
		state, err := msgpack.Unmarshal(value.MsgPack, valueType)
		require.NoError(t, err)
		return state
	}
	checkChainingAllowed := func(t *testing.T, state, want cty.Value) {
		t.Helper()
		clusterConfig := state.GetAttr("cluster_config").Index(cty.NumberIntVal(0))
		mongocfg := clusterConfig.GetAttr("mongocfg")
		require.Equal(t, 1, mongocfg.LengthInt(), "the sibling setting should keep the mongocfg block in state")
		chainingAllowed := mongocfg.Index(cty.NumberIntVal(0)).GetAttr("chaining_allowed")
		require.True(t, chainingAllowed.RawEquals(want), "got %s for chaining_allowed, want %s", chainingAllowed.GoString(), want.GoString())
	}

	configBlock := func(includeMongocfg bool, override *wrapperspb.BoolValue) []map[string]interface{} {
		clusterConfig := map[string]interface{}{"version": version}
		if includeMongocfg {
			daemonConfig := map[string]interface{}{"net": []map[string]interface{}{{"max_incoming_connections": 1024}}}
			if override != nil {
				daemonConfig["chaining_allowed"] = override.Value
			}
			clusterConfig["mongocfg"] = []map[string]interface{}{daemonConfig}
		}
		return []map[string]interface{}{clusterConfig}
	}
	priorState := func(t *testing.T, override *wrapperspb.BoolValue) *tfprotov5.DynamicValue {
		t.Helper()
		return encode(t, map[string]interface{}{
			"id":             "test-cluster",
			"name":           "test-cluster",
			"cluster_config": configBlock(true, override),
		})
	}
	null := cty.NullVal(cty.Bool)
	for _, test := range []struct {
		name     string
		override *wrapperspb.BoolValue
		want     cty.Value
	}{
		{name: "refresh removes a legacy false when the API omits the override", want: null},
		{name: "refresh preserves an explicit false from the API", override: wrapperspb.Bool(false), want: cty.False},
	} {
		t.Run(test.name, func(t *testing.T) {
			serviceConfig.MongodbConfig.Mongocfg.Config.UserConfig.ChainingAllowed = test.override
			response, err := server.ReadResource(t.Context(), &tfprotov5.ReadResourceRequest{
				TypeName:     clusterResourceType,
				CurrentState: priorState(t, wrapperspb.Bool(false)),
			})
			require.NoError(t, err)
			checkChainingAllowed(t, decode(t, response.Diagnostics, response.NewState), test.want)
		})
	}
	for _, test := range []struct {
		name         string
		prior        *wrapperspb.BoolValue
		include      bool
		configured   *wrapperspb.BoolValue
		want         cty.Value
		mask         bool
		chainingOnly bool
		ignoreChange bool
	}{
		{name: "plan preserves null during unrelated update", want: null},
		{name: "plan keeps an existing override when the block is omitted", prior: wrapperspb.Bool(false), want: cty.False},
		{name: "plan adds an explicit false override with no other changes", include: true, configured: wrapperspb.Bool(false), want: cty.False, mask: true, chainingOnly: true},
		{name: "plan adds an explicit true override", include: true, configured: wrapperspb.Bool(true), want: cty.True, mask: true},
		{name: "plan clears a false override from a configured block", include: true, prior: wrapperspb.Bool(false), want: null, mask: true},
		{name: "plan respects ignore_changes", include: true, prior: wrapperspb.Bool(true), configured: wrapperspb.Bool(false), want: cty.True, ignoreChange: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fields := map[string]interface{}{
				"name":           "test-cluster",
				"cluster_config": configBlock(test.include, test.configured),
			}
			if !test.chainingOnly {
				fields["description"] = "unrelated change"
			}
			config := encode(t, fields)
			fields["id"] = "test-cluster"
			if test.ignoreChange {
				fields["cluster_config"] = configBlock(true, test.prior)
			}
			prior := priorState(t, test.prior)
			response, err := server.PlanResourceChange(t.Context(), &tfprotov5.PlanResourceChangeRequest{
				TypeName:         clusterResourceType,
				PriorState:       prior,
				ProposedNewState: encode(t, fields),
				Config:           config,
			})
			require.NoError(t, err)
			state := decode(t, response.Diagnostics, response.PlannedState)
			if !test.chainingOnly {
				require.Equal(t, "unrelated change", state.GetAttr("description").AsString())
			}
			checkChainingAllowed(t, state, test.want)

			apply, err := server.ApplyResourceChange(t.Context(), &tfprotov5.ApplyResourceChangeRequest{
				TypeName:       clusterResourceType,
				PriorState:     prior,
				PlannedState:   response.PlannedState,
				PlannedPrivate: response.PlannedPrivate,
				Config:         config,
			})
			require.NoError(t, err)
			checkChainingAllowed(t, decode(t, apply.Diagnostics, apply.NewState), test.want)
			if test.want.IsNull() {
				require.Nil(t, appliedOverride)
			} else {
				require.NotNil(t, appliedOverride)
				require.Equal(t, test.want.True(), appliedOverride.Value)
			}
			const path = "config_spec.mongodb.mongocfg.config.chaining_allowed"
			if test.mask {
				require.Contains(t, appliedMask, path)
			} else {
				require.NotContains(t, appliedMask, path)
			}
		})
	}
}

package mdb_greenplum_resource_group

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	providerschema "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/greenplum/v1"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type resourceGroupPlanTestProvider struct{}

func (*resourceGroupPlanTestProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "yandex"
}

func (*resourceGroupPlanTestProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = providerschema.Schema{}
}

func (*resourceGroupPlanTestProvider) Configure(context.Context, provider.ConfigureRequest, *provider.ConfigureResponse) {
}

func (*resourceGroupPlanTestProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{NewResource}
}

func (*resourceGroupPlanTestProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{NewDataSource}
}

func resourceGroupPlanTestState(t *testing.T, model ResourceGroup) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	s := getSchema(ctx)
	model.Timeouts = timeouts.Value{Object: types.ObjectNull(s.Attributes["timeouts"].GetType().(timeouts.Type).AttrTypes)}
	state := tfsdk.State{Schema: s}
	diags := state.Set(ctx, model)
	require.False(t, diags.HasError(), "%v", diags)
	return state
}

func TestResourceGroupPlanPreservesAPIDefaults(t *testing.T) {
	ctx := context.Background()
	server := providerserver.NewProtocol6(&resourceGroupPlanTestProvider{})()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	for _, d := range schemas.Diagnostics {
		require.NotEqual(t, tfprotov6.DiagnosticSeverityError, d.Severity, "%s: %s", d.Summary, d.Detail)
	}

	for _, engine := range []struct {
		name   string
		api    *greenplum.ResourceGroup
		config ResourceGroup
	}{
		{
			name: "Greenplum",
			api: &greenplum.ResourceGroup{
				Name: "group", IsUserDefined: wrapperspb.Bool(true),
				Concurrency: wrapperspb.Int64(20), CpuRateLimit: wrapperspb.Int64(25),
				MemoryLimit: wrapperspb.Int64(0), MemorySharedQuota: wrapperspb.Int64(80),
				MemorySpillRatio: wrapperspb.Int64(0),
			},
			config: ResourceGroup{CpuRateLimit: types.Int64Value(25)},
		},
		{
			name: "Cloudberry",
			api: &greenplum.ResourceGroup{
				Name: "group", IsUserDefined: wrapperspb.Bool(true),
				Concurrency: wrapperspb.Int64(20), CpuMaxPercent: wrapperspb.Int64(80),
				CpuWeight: wrapperspb.Int64(100), MemoryQuota: wrapperspb.Int64(-1),
				MinCost: wrapperspb.Int64(0),
			},
			config: ResourceGroup{CpuMaxPercent: types.Int64Value(80)},
		},
	} {
		for _, tc := range []struct {
			name        string
			concurrency types.Int64
			wantPaths   []string
		}{
			{name: "omitted", concurrency: types.Int64Null()},
			{name: "explicit default", concurrency: types.Int64Value(20)},
			{name: "explicit zero", concurrency: types.Int64Value(0), wantPaths: []string{"resource_group.concurrency"}},
			{name: "explicit override", concurrency: types.Int64Value(5), wantPaths: []string{"resource_group.concurrency"}},
		} {
			t.Run(engine.name+"/"+tc.name, func(t *testing.T) {
				model := ResourceGroup{Id: types.StringValue("cluster:group"), ClusterID: types.StringValue("cluster")}
				var diags diag.Diagnostics
				resourceGroupToState(ctx, engine.api, &model, &diags)
				require.False(t, diags.HasError(), "%v", diags)
				prior := resourceGroupPlanTestState(t, model)

				config := engine.config
				config.ClusterID = model.ClusterID
				config.Name = model.Name
				config.Concurrency = tc.concurrency
				configured := resourceGroupPlanTestState(t, config)
				priorDynamic, err := tfprotov6.NewDynamicValue(prior.Raw.Type(), prior.Raw)
				require.NoError(t, err)
				configDynamic, err := tfprotov6.NewDynamicValue(configured.Raw.Type(), configured.Raw)
				require.NoError(t, err)
				// Terraform Core carries prior values into the proposal for omitted
				// Computed attributes. Optional-only attributes remain null.
				var proposedValues, priorValues map[string]tftypes.Value
				require.NoError(t, configured.Raw.As(&proposedValues))
				require.NoError(t, prior.Raw.As(&priorValues))
				for name, attribute := range getSchema(ctx).Attributes {
					if attribute.IsComputed() && proposedValues[name].IsNull() {
						proposedValues[name] = priorValues[name]
					}
				}
				proposedDynamic, err := tfprotov6.NewDynamicValue(prior.Raw.Type(), tftypes.NewValue(prior.Raw.Type(), proposedValues))
				require.NoError(t, err)
				response, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
					TypeName: "yandex_mdb_greenplum_resource_group", PriorState: &priorDynamic,
					Config: &configDynamic, ProposedNewState: &proposedDynamic,
				})
				require.NoError(t, err)
				for _, d := range response.Diagnostics {
					require.NotEqual(t, tfprotov6.DiagnosticSeverityError, d.Severity, "%s: %s", d.Summary, d.Detail)
				}
				require.NotNil(t, response.PlannedState)
				raw, err := response.PlannedState.Unmarshal(prior.Raw.Type())
				require.NoError(t, err)
				plan := tfsdk.Plan{Schema: prior.Schema, Raw: raw}
				var planned ResourceGroup
				diags = plan.Get(ctx, &planned)
				require.False(t, diags.HasError(), "%v", diags)
				paths, diags := getUpdatePaths(resourceGroupFromState(&planned), resourceGroupFromState(&model))
				require.False(t, diags.HasError(), "%v", diags)
				require.Equal(t, tc.wantPaths, paths)

				if len(tc.wantPaths) == 0 {
					require.True(t, prior.Raw.Equal(raw), "API defaults must not produce a diff; plan: %s", raw)
				} else {
					require.Equal(t, tc.concurrency, planned.Concurrency)
				}
			})
		}
	}
}

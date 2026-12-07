package mdb_greenplum_user

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	provider_config "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/resourceid"
)

type bindingDataSource struct {
	providerConfig *provider_config.Config
}

func NewDataSource() datasource.DataSource {
	return &bindingDataSource{}
}

func (d *bindingDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdb_greenplum_user"
}

func (d *bindingDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	providerConfig, ok := req.ProviderData.(*provider_config.Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected DataSource Configure Type",
			fmt.Sprintf("Expected *provider_config.Config, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	d.providerConfig = providerConfig
}

func (d *bindingDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Get information about a greenplum user.",
		Attributes: map[string]schema.Attribute{
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Update: true,
				Delete: true,
			}),
			"id": schema.StringAttribute{
				MarkdownDescription: getSchema(ctx).Attributes["id"].GetMarkdownDescription(),
				Computed:            true,
			},
			"cluster_id": schema.StringAttribute{
				MarkdownDescription: getSchema(ctx).Attributes["cluster_id"].GetMarkdownDescription(),
				Required:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: getSchema(ctx).Attributes["name"].GetMarkdownDescription(),
				Required:            true,
			},
			"password": schema.StringAttribute{
				MarkdownDescription: getSchema(ctx).Attributes["password"].GetMarkdownDescription(),
				Sensitive:           true,
				Computed:            true,
			},
			"settings": schema.SingleNestedAttribute{
				MarkdownDescription: getSchema(ctx).Attributes["settings"].GetMarkdownDescription(),
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"pool_mode": schema.StringAttribute{
						MarkdownDescription: getSchema(ctx).Attributes["settings"].(resourceschema.SingleNestedAttribute).Attributes["pool_mode"].GetMarkdownDescription(),
						Computed:            true,
					},
					"pool_size": schema.Int64Attribute{
						MarkdownDescription: getSchema(ctx).Attributes["settings"].(resourceschema.SingleNestedAttribute).Attributes["pool_size"].GetMarkdownDescription(),
						Computed:            true,
					},
					"pool_client_idle_timeout": schema.Int64Attribute{
						MarkdownDescription: getSchema(ctx).Attributes["settings"].(resourceschema.SingleNestedAttribute).Attributes["pool_client_idle_timeout"].GetMarkdownDescription(),
						Computed:            true,
					},
					"pool_idle_in_transaction_timeout": schema.Int64Attribute{
						MarkdownDescription: getSchema(ctx).Attributes["settings"].(resourceschema.SingleNestedAttribute).Attributes["pool_idle_in_transaction_timeout"].GetMarkdownDescription(),
						Computed:            true,
					},
					"pool_discard": schema.BoolAttribute{
						MarkdownDescription: getSchema(ctx).Attributes["settings"].(resourceschema.SingleNestedAttribute).Attributes["pool_discard"].GetMarkdownDescription(),
						Computed:            true,
					},
				},
			},
			"resource_group": schema.StringAttribute{
				MarkdownDescription: getSchema(ctx).Attributes["resource_group"].GetMarkdownDescription(),
				Computed:            true,
			},
		},
	}
}

func (d *bindingDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state dataSourceUser
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cid := state.ClusterID.ValueString()
	userName := state.Name.ValueString()
	user := readUser(ctx, d.providerConfig.SDKv2, &resp.Diagnostics, cid, userName)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Id = types.StringValue(resourceid.Construct(cid, userName))

	dataSourceUserToState(user, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

package framework

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework-validators/providervalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	provider_config "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	configutil "github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
	configuration "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig/framework"
)

type saKeyValidator struct{}

func (v saKeyValidator) Description(ctx context.Context) string {
	return "Validate Service Account Key"
}

func (v saKeyValidator) MarkdownDescription(ctx context.Context) string {
	return "Validate Service Account Key"
}

func (v saKeyValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	saKey := req.ConfigValue.ValueString()
	if len(saKey) == 0 {
		return
	}
	if _, err := os.Stat(saKey); err == nil {
		return
	}
	var _f map[string]interface{}
	if err := json.Unmarshal([]byte(saKey), &_f); err != nil {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid SA Key",
			fmt.Sprintf("JSON in %q are not valid: %s", saKey, err),
		)
	}
}

type Provider struct {
	emptyFolder       bool
	config            *configuration.Config
	configOnce        sync.Once
	discoverEndpoints provider_config.DiscoverEndpoints
}

func NewFrameworkProvider() provider.Provider {
	return &Provider{}
}

func NewFrameworkProviderWithDiscovery(discover provider_config.DiscoverEndpoints) *Provider {
	return &Provider{discoverEndpoints: discover}
}

func (p *Provider) ConfigValidators(ctx context.Context) []provider.ConfigValidator {
	return []provider.ConfigValidator{
		providervalidator.Conflicting(
			path.MatchRoot("token"),
			path.MatchRoot("service_account_key_file"),
		),
	}
}

func (p *Provider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "yandex"
}

func (p *Provider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: common.Descriptions["endpoint"],
			},
			"folder_id": schema.StringAttribute{
				Optional:    true,
				Description: common.Descriptions["folder_id"],
			},
			"cloud_id": schema.StringAttribute{
				Optional:    true,
				Description: common.Descriptions["cloud_id"],
			},
			"organization_id": schema.StringAttribute{
				Optional:    true,
				Description: common.Descriptions["organization_id"],
			},
			"region_id": schema.StringAttribute{
				Optional:    true,
				Description: common.Descriptions["region_id"],
			},
			"zone": schema.StringAttribute{
				Optional:    true,
				Description: common.Descriptions["zone"],
			},
			"token": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: common.Descriptions["token"],
			},
			"service_account_key_file": schema.StringAttribute{ // TODO: finish
				Optional:    true,
				Description: common.Descriptions["service_account_key_file"],
				Validators: []validator.String{
					saKeyValidator{},
				},
			},
			"insecure": schema.BoolAttribute{
				Optional:    true,
				Description: common.Descriptions["insecure"],
			},
			"plaintext": schema.BoolAttribute{
				Optional:    true,
				Description: common.Descriptions["plaintext"],
			},
			"max_retries": schema.Int64Attribute{
				Optional:    true,
				Description: common.Descriptions["max_retries"],
			},
		},
	}
	attributes, err := configuration.Attributes(resp.Schema.Attributes, common.Descriptions)
	if err != nil {
		resp.Diagnostics.AddError("Conflicting provider attributes", err.Error())
		return
	}
	resp.Schema.Attributes = attributes
}

func setToDefaultBoolIfNeeded(field types.Bool, osEnvName string, defaultVal bool) types.Bool {
	if field.IsUnknown() || field.IsNull() {
		env := os.Getenv(osEnvName)
		v, err := strconv.ParseBool(env)
		if err != nil {
			return types.BoolValue(v)
		}
		return types.BoolValue(defaultVal)
	}
	return field
}

func setDefaults(config provider_config.State) provider_config.State {
	config.Endpoint = types.StringValue(configutil.StringOrEnv(config.Endpoint.ValueString(), "YC_ENDPOINT", common.DefaultEndpoint))
	config.FolderID = types.StringValue(configutil.StringOrEnv(config.FolderID.ValueString(), "YC_FOLDER_ID", ""))
	config.CloudID = types.StringValue(configutil.StringOrEnv(config.CloudID.ValueString(), "YC_CLOUD_ID", ""))
	config.OrganizationID = types.StringValue(configutil.StringOrEnv(config.OrganizationID.ValueString(), "YC_ORGANIZATION_ID", ""))
	config.Region = types.StringValue(configutil.StringOrEnv(config.Region.ValueString(), "YC_REGION", common.DefaultRegion))
	config.Zone = types.StringValue(configutil.StringOrEnv(config.Zone.ValueString(), "YC_ZONE", ""))
	config.Token = types.StringValue(configutil.StringOrEnv(config.Token.ValueString(), "YC_TOKEN", ""))
	config.ServiceAccountKeyFileOrContent = types.StringValue(configutil.StringOrEnv(config.ServiceAccountKeyFileOrContent.ValueString(), "YC_SERVICE_ACCOUNT_KEY_FILE", ""))

	config.Insecure = setToDefaultBoolIfNeeded(config.Insecure, "YC_INSECURE", false)
	config.Plaintext = setToDefaultBoolIfNeeded(config.Plaintext, "YC_PLAINTEXT", false)

	if config.MaxRetries.IsUnknown() || config.MaxRetries.IsNull() {
		config.MaxRetries = types.Int64Value(common.DefaultMaxRetries)
	}

	return config
}

func (p *Provider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	// Add a nil check when handling ProviderData because Terraform
	// sets that data after it calls the ConfigureProvider RPC.
	if req.Config.Raw.IsNull() {
		return
	}
	// Unmarshal config
	p.configOnce.Do(func() {
		p.config = &configuration.Config{}
		var state configuration.State
		resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
		p.config.UserAgent = types.StringValue(req.TerraformVersion)
		if p.discoverEndpoints != nil && provider_config.AcceptanceSDK == nil {
			p.config.DiscoverEndpoints = p.discoverEndpoints
			// An explicit Terraform value takes precedence over the environment.
			if state.Insecure.IsNull() || state.Insecure.IsUnknown() {
				value, _ := strconv.ParseBool(os.Getenv("YC_INSECURE"))
				state.Insecure = types.BoolValue(value)
			}
			if state.Plaintext.IsNull() || state.Plaintext.IsUnknown() {
				value, _ := strconv.ParseBool(os.Getenv("YC_PLAINTEXT"))
				state.Plaintext = types.BoolValue(value)
			}
		}
		state.State = setDefaults(state.State)
		state.ApplyDefaults()
		if p.emptyFolder {
			state.FolderID = types.StringValue("")
		}

		p.config.ProviderState = state
		resp.Diagnostics.Append(p.config.InitAndValidate(ctx, req.TerraformVersion, false, resp.Diagnostics)...)
	})

	resp.ResourceData = &p.config.Config
	resp.DataSourceData = &p.config.Config
}

func (p *Provider) GetConfig() configuration.Config {
	if p.config == nil {
		return configuration.Config{}
	}
	return *p.config
}

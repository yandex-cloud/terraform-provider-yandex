package providerconfig

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	frameworkconfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/framework/s3"
)

type StorageState struct {
	StorageEndpoint       types.String `tfsdk:"storage_endpoint"`
	StorageAccessKey      types.String `tfsdk:"storage_access_key"`
	StorageSecretKey      types.String `tfsdk:"storage_secret_key"`
	SharedCredentialsFile types.String `tfsdk:"shared_credentials_file"`
	Profile               types.String `tfsdk:"profile"`
}

func FrameworkAttributes(descriptions map[string]string) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"storage_endpoint":        schema.StringAttribute{Optional: true, Description: descriptions["storage_endpoint"]},
		"storage_access_key":      schema.StringAttribute{Optional: true, Description: descriptions["storage_access_key"]},
		"storage_secret_key":      schema.StringAttribute{Optional: true, Sensitive: true, Description: descriptions["storage_secret_key"]},
		"shared_credentials_file": schema.StringAttribute{Optional: true, Description: descriptions["shared_credentials_file"]},
		"profile":                 schema.StringAttribute{Optional: true, Description: descriptions["profile"]},
	}
}

func (s *StorageState) ApplyDefaults() {
	s.StorageEndpoint = types.StringValue(config.StringOrEnv(s.StorageEndpoint.ValueString(), "YC_STORAGE_ENDPOINT_URL", DefaultEndpoint))
	s.StorageAccessKey = types.StringValue(config.StringOrEnv(s.StorageAccessKey.ValueString(), "YC_STORAGE_ACCESS_KEY", ""))
	s.StorageSecretKey = types.StringValue(config.StringOrEnv(s.StorageSecretKey.ValueString(), "YC_STORAGE_SECRET_KEY", ""))
	if s.Profile.IsUnknown() || s.Profile.IsNull() {
		s.Profile = types.StringValue("default")
	}
}

// StorageConfig retains the default S3 client for one Framework provider configuration.
type StorageConfig struct {
	clients s3.ClientProvider
}

func (c *StorageConfig) Initialize(ctx context.Context, state StorageState, token func(context.Context) (string, error)) error {
	return c.clients.Initialize(ctx, state.StorageEndpoint.ValueString(), state.StorageAccessKey.ValueString(), state.StorageSecretKey.ValueString(), token)
}

func (c *StorageConfig) GetS3Client(ctx context.Context, accessKey, secretKey, endpoint string) (*s3.Client, error) {
	return c.clients.Get(ctx, accessKey, secretKey, endpoint)
}

func SweeperState() StorageState {
	return StorageState{StorageEndpoint: types.StringValue(os.Getenv("YC_STORAGE_ENDPOINT_URL"))}
}

// FrameworkS3Client reads the service capability supplied by provider assembly.
func FrameworkS3Client(ctx context.Context, c *frameworkconfig.Config, accessKey, secretKey string) (*s3.Client, error) {
	if service, ok := c.ServiceData.(interface {
		GetS3Client(context.Context, string, string) (*s3.Client, error)
	}); ok {
		return service.GetS3Client(ctx, accessKey, secretKey)
	}
	var unconfigured StorageConfig
	return unconfigured.GetS3Client(ctx, accessKey, secretKey, "")
}

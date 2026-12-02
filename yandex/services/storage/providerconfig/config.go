package providerconfig

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	configutil "github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/sdkcommon/s3"
)

// StorageSDKConfig carries Object Storage settings read from provider configuration.
type StorageSDKConfig struct {
	StorageEndpoint string
	// These access keys are used when storage data/resource does not specify its own keys.
	StorageAccessKey      string
	StorageSecretKey      string
	SharedCredentialsFile string
	Profile               string
}

// SDKClientProvider retains the credentials and default client for one provider instance.
// Settings are supplied on each call so the provider keeps a single source of truth.
type SDKClientProvider struct {
	sharedCredentials *s3.SharedCredentials
	storageClients    s3.ClientProvider
}

func ReadSDKConfig(d *schema.ResourceData) StorageSDKConfig {
	profile := d.Get("profile").(string)
	if profile == "" {
		profile = "default"
	}
	return StorageSDKConfig{
		StorageEndpoint:       configutil.StringOrEnv(d.Get("storage_endpoint").(string), "YC_STORAGE_ENDPOINT_URL", DefaultEndpoint),
		StorageAccessKey:      configutil.StringOrEnv(d.Get("storage_access_key").(string), "YC_STORAGE_ACCESS_KEY", ""),
		StorageSecretKey:      configutil.StringOrEnv(d.Get("storage_secret_key").(string), "YC_STORAGE_SECRET_KEY", ""),
		SharedCredentialsFile: d.Get("shared_credentials_file").(string),
		Profile:               profile,
	}
}

func (c *SDKClientProvider) Initialize(ctx context.Context, settings StorageSDKConfig, token func(context.Context) (string, error)) error {
	if settings.SharedCredentialsFile != "" {
		provider := s3.SharedCredentialsProvider{Filename: settings.SharedCredentialsFile, Profile: settings.Profile}
		sharedCredentials, err := provider.Retrieve()
		if err != nil {
			return err
		}
		c.sharedCredentials = sharedCredentials
	}
	return c.storageClients.Initialize(ctx, settings.StorageEndpoint, settings.StorageAccessKey, settings.StorageSecretKey, c.sharedCredentials, token)
}

// DefaultS3Client returns the shared storage client initialized during configuration.
func (c *SDKClientProvider) DefaultS3Client() *s3.Client {
	return c.storageClients.Default()
}

// GetS3Client selects the configured default client or uses resource credentials.
func (c *SDKClientProvider) GetS3Client(ctx context.Context, accessKey, secretKey, endpoint string) (*s3.Client, error) {
	return c.storageClients.Get(ctx, accessKey, secretKey, endpoint)
}

// SweeperSDKConfig preserves the explicit endpoint selected by the sweeper environment.
func SweeperSDKConfig() StorageSDKConfig {
	return StorageSDKConfig{StorageEndpoint: os.Getenv("YC_STORAGE_ENDPOINT_URL")}
}

package providerconfig

import storageprovider "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/providerconfig"

// NewSweeperConfig starts the SDK sweeper configuration with service-owned settings.
func NewSweeperConfig() *Config {
	return &Config{StorageEndpoint: storageprovider.SweeperSDKConfig().StorageEndpoint}
}

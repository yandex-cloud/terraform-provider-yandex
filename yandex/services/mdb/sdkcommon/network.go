package sdkcommon

import (
	"fmt"

	"github.com/yandex-cloud/terraform-provider-yandex/common"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func ExpandAndValidateNetworkId(d *schema.ResourceData, config *providerconfig.Config) (string, error) {
	networkID := d.Get("network_id").(string)
	if config.Endpoint == common.DefaultEndpoint && len(networkID) == 0 {
		return "", fmt.Errorf("empty network_id field")
	}
	return networkID, nil
}

package pluginsdk

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	vpcsdk "github.com/yandex-cloud/go-sdk/v2/services/vpc/v1"

	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func DataSourceYandexVPCNetwork() *schema.Resource {
	return &schema.Resource{
		Description: "Get information about a Yandex VPC network. For more information, see [Yandex Cloud VPC](https://yandex.cloud/docs/vpc/concepts/index).\n\nThis data source is used to define [VPC Networks](https://yandex.cloud/docs/vpc/concepts/network) that can be used by other resources.\n\n~> One of `network_id` or `name` should be specified.\n",

		Read: dataSourceYandexVPCNetworkRead,
		Schema: map[string]*schema.Schema{
			"network_id": {
				Type:        schema.TypeString,
				Description: "ID of the network.",
				Optional:    true,
				Computed:    true,
			},
			"name": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["name"],
				Optional:    true,
				Computed:    true,
			},
			"folder_id": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["folder_id"],
				Optional:    true,
				Computed:    true,
			},
			"description": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["description"],
				Computed:    true,
			},
			"labels": {
				Type:        schema.TypeMap,
				Description: common.ResourceDescriptions["labels"],
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Set:         schema.HashString,
			},
			"subnet_ids": {
				Type:        schema.TypeList,
				Description: common.ResourceDescriptions["subnet_ids"],
				Computed:    true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"default_security_group_id": {
				Type:        schema.TypeString,
				Description: ResourceYandexVPCNetwork().Schema["default_security_group_id"].Description,
				Computed:    true,
			},
			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},
		},
	}
}

func dataSourceYandexVPCNetworkRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)
	ctx := config.Context()

	err := sdkcommon.CheckOneOf(d, "network_id", "name")
	if err != nil {
		return err
	}

	networkID := d.Get("network_id").(string)
	_, networkNameOk := d.GetOk("name")

	if networkNameOk {
		networkID, err = sdkcommon.ResolveObjectIDV2(ctx, config, d, sdkcommon.ResolverWithClient(vpcsdk.NewNetworkClient(config.SDK), vpcsdk.NetworkResolver))
		if err != nil {
			return fmt.Errorf("failed to resolve data source network by name: %v", err)
		}
	}

	d.SetId(networkID)

	if err := d.Set("network_id", networkID); err != nil {
		return err
	}

	return yandexVPCNetworkRead(d, meta, networkID)
}

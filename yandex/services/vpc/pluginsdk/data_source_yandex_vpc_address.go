package pluginsdk

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	vpcsdk "github.com/yandex-cloud/go-sdk/v2/services/vpc/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func DataSourceYandexVPCAddress() *schema.Resource {
	return &schema.Resource{
		Description: "Get information about a Yandex VPC address. For more information, see [the official documentation](https://yandex.cloud/docs/vpc/concepts/address).\n\nThis data source is used to define [VPC Address](https://yandex.cloud/docs/vpc/concepts/address) that can be used by other resources.\n\n~> One of `address_id` or `name` should be specified.\n",

		Read: dataSourceYandexVPCAddressRead,
		Schema: map[string]*schema.Schema{
			"address_id": {
				Type:        schema.TypeString,
				Description: "ID of the address.",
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
			"external_ipv4_address": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "External IPv4 address specification.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"address": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Value of address.",
						},
						"zone_id": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Availability zone of the address.",
						},
						"ddos_protection_provider": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "DDoS protection provider ID.",
						},
						"outgoing_smtp_capability": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Outgoing SMTP capability.",
						},
					},
				},
			},
			"internal_ipv4_address": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Internal IPv4 address specification.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"address": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Value of address.",
						},
						"subnet_id": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Subnet ID of the address.",
						},
					},
				},
			},
			"reserved": {
				Type:        schema.TypeBool,
				Description: ResourceYandexVPCAddress().Schema["reserved"].Description,
				Computed:    true,
			},
			"used": {
				Type:        schema.TypeBool,
				Description: ResourceYandexVPCAddress().Schema["used"].Description,
				Computed:    true,
			},
			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},
			"deletion_protection": {
				Type:        schema.TypeBool,
				Description: common.ResourceDescriptions["deletion_protection"],
				Computed:    true,
			},
			"dns_record": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "DNS record specifications.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"dns_zone_id": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "ID of the public DNS zone.",
						},
						"fqdn": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "DNS record name (absolute or relative to the DNS zone in use).",
						},
						"ttl": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "TTL of record.",
						},
						"ptr": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "PTR record status.",
						},
					},
				},
			},
		},
	}
}

func dataSourceYandexVPCAddressRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	err := sdkcommon.CheckOneOf(d, "address_id", "name")
	if err != nil {
		return err
	}

	addressID := d.Get("address_id").(string)
	_, nameOk := d.GetOk("name")

	if nameOk {
		addressID, err = sdkcommon.ResolveObjectIDV2(config.Context(), config, d, sdkcommon.ResolverWithClient(vpcsdk.NewAddressClient(config.SDK), vpcsdk.AddressResolver))
		if err != nil {
			return addressError("failed to resolve data source address by name: %v", err)
		}
	}

	if err := yandexVPCAddressRead(d, meta, addressID); err != nil {
		return err
	}

	d.SetId(addressID)

	return d.Set("address_id", addressID)
}

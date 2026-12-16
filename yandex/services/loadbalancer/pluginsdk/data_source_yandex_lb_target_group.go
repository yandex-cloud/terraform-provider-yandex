package pluginsdk

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/loadbalancer/v1"
	sdkresolversv2 "github.com/yandex-cloud/go-sdk/v2/pkg/sdkresolvers"
	loadbalancersdk "github.com/yandex-cloud/go-sdk/v2/services/loadbalancer/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func DataSourceYandexLBTargetGroup() *schema.Resource {
	return &schema.Resource{
		Description: "Get information about a Yandex Load Balancer target group. For more information, see [the official documentation](https://yandex.cloud/docs/load-balancer/quickstart).\nThis data source is used to define [Load Balancer Target Groups](https://yandex.cloud/docs/load-balancer/concepts/target-resources) that can be used by other resources.\n\n~> One of `target_group_id` or `name` should be specified.\n",

		Read: dataSourceYandexLBTargetGroupRead,
		Schema: map[string]*schema.Schema{
			"target_group_id": {
				Type:        schema.TypeString,
				Description: "Target Group ID.",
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

			"target": {
				Type:     schema.TypeSet,
				Computed: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"subnet_id": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"address": {
							Type:     schema.TypeString,
							Computed: true,
						},
					},
				},
				Set: resourceLBTargetGroupTargetHash,
			},

			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},
		},
	}
}

func dataSourceYandexLBTargetGroupRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)
	ctx := config.Context()
	client := loadbalancersdk.NewTargetGroupClient(config.SDK)

	err := sdkcommon.CheckOneOf(d, "target_group_id", "name")
	if err != nil {
		return err
	}

	tgID := d.Get("target_group_id").(string)
	_, tgNameOk := d.GetOk("name")

	if tgNameOk {
		tgID, err = sdkcommon.ResolveObjectIDV2(ctx, config, d, func(name string, opts ...sdkresolversv2.ResolveOption) sdkresolversv2.Resolver {
			return loadbalancersdk.TargetGroupResolver(name, client, opts...)
		})
		if err != nil {
			return fmt.Errorf("failed to resolve data source target group by name: %v", err)
		}
	}

	tg, err := client.Get(ctx, &loadbalancer.GetTargetGroupRequest{
		TargetGroupId: tgID,
	})

	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("target group with ID %q", tgID))
	}

	targets, err := flattenLBTargets(tg)
	if err != nil {
		return err
	}

	d.Set("target_group_id", tg.Id)
	d.Set("name", tg.Name)
	d.Set("description", tg.Description)
	d.Set("created_at", sdkcommon.GetTimestamp(tg.CreatedAt))
	d.Set("folder_id", tg.FolderId)

	if err := d.Set("labels", tg.Labels); err != nil {
		return err
	}

	if err := d.Set("target", targets); err != nil {
		return err
	}

	d.SetId(tg.Id)

	return nil
}

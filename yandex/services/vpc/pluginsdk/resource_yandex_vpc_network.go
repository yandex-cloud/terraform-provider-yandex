package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"google.golang.org/genproto/protobuf/field_mask"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/vpc/v1"
	vpcsdk "github.com/yandex-cloud/go-sdk/v2/services/vpc/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

const YandexVPCNetworkDefaultTimeout = 1 * time.Minute

func ResourceYandexVPCNetwork() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a network within the Yandex Cloud. For more information, see [the official documentation](https://yandex.cloud/docs/vpc/concepts/network#network).\n\n* How-to Guides\n  * [Cloud Networking](https://yandex.cloud/docs/vpc/)\n  * [VPC Addressing](https://yandex.cloud/docs/vpc/concepts/address)\n",

		Create: resourceYandexVPCNetworkCreate,
		Read:   resourceYandexVPCNetworkRead,
		Update: resourceYandexVPCNetworkUpdate,
		Delete: resourceYandexVPCNetworkDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(YandexVPCNetworkDefaultTimeout),
			Update: schema.DefaultTimeout(YandexVPCNetworkDefaultTimeout),
			Delete: schema.DefaultTimeout(YandexVPCNetworkDefaultTimeout),
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"name": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["name"],
				Optional:    true,
				Computed:    true,
			},

			"description": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["description"],
				Optional:    true,
			},

			"folder_id": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["folder_id"],
				Computed:    true,
				Optional:    true,
				ForceNew:    true,
			},

			"labels": {
				Type:        schema.TypeMap,
				Description: common.ResourceDescriptions["labels"],
				Optional:    true,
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
				Description: "ID of default Security Group of this network.",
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

func resourceYandexVPCNetworkCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return fmt.Errorf("Error expanding labels while creating network: %s", err)
	}

	folderID, err := sdkcommon.GetFolderID(d, config)
	if err != nil {
		return fmt.Errorf("Error getting folder ID while creating network: %s", err)
	}

	req := vpc.CreateNetworkRequest{
		FolderId:    folderID,
		Name:        d.Get("name").(string),
		Description: d.Get("description").(string),
		Labels:      labels,
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutCreate))
	defer cancel()

	client := vpcsdk.NewNetworkClient(config.SDK)

	op, err := client.Create(ctx, &req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to create network: %s", err)
	}

	md := op.Metadata()
	d.SetId(md.NetworkId)

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error while waiting operation to create network: %s", err)
	}

	return resourceYandexVPCNetworkRead(d, meta)
}

func resourceYandexVPCNetworkRead(d *schema.ResourceData, meta interface{}) error {
	return yandexVPCNetworkRead(d, meta, d.Id())
}

func yandexVPCNetworkRead(d *schema.ResourceData, meta interface{}, id string) error {
	config := meta.(*providerconfig.Config)

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutRead))
	defer cancel()

	client := vpcsdk.NewNetworkClient(config.SDK)

	network, err := client.Get(ctx, &vpc.GetNetworkRequest{
		NetworkId: id,
	})

	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Network %q", d.Get("name").(string)))
	}

	subnets, err := client.ListSubnets(ctx, &vpc.ListNetworkSubnetsRequest{
		NetworkId: id,
	})

	if err != nil {
		return err
	}

	subnetIds := make([]string, len(subnets.Subnets))
	for i, subnet := range subnets.Subnets {
		subnetIds[i] = subnet.Id
	}

	d.Set("created_at", sdkcommon.GetTimestamp(network.CreatedAt))
	d.Set("name", network.Name)
	d.Set("folder_id", network.FolderId)
	d.Set("description", network.Description)
	d.Set("default_security_group_id", network.DefaultSecurityGroupId)
	if err := d.Set("subnet_ids", subnetIds); err != nil {
		return err
	}

	return d.Set("labels", network.Labels)
}

func resourceYandexVPCNetworkUpdate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	d.Partial(true)

	req := &vpc.UpdateNetworkRequest{
		NetworkId:  d.Id(),
		UpdateMask: &field_mask.FieldMask{},
	}

	if d.HasChange("labels") {
		labelsProp, err := sdkcommon.ExpandLabels(d.Get("labels"))
		if err != nil {
			return err
		}

		req.Labels = labelsProp
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "labels")
	}

	if d.HasChange("name") {
		req.Name = d.Get("name").(string)
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "name")
	}

	if d.HasChange("description") {
		req.Description = d.Get("description").(string)
		req.UpdateMask.Paths = append(req.UpdateMask.Paths, "description")
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutUpdate))
	defer cancel()

	client := vpcsdk.NewNetworkClient(config.SDK)

	op, err := client.Update(ctx, req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to update Network %q: %s", d.Id(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error updating Network %q: %s", d.Id(), err)
	}

	d.Partial(false)

	return resourceYandexVPCNetworkRead(d, meta)
}

func resourceYandexVPCNetworkDelete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	log.Printf("[DEBUG] Deleting Network %q", d.Id())

	req := &vpc.DeleteNetworkRequest{
		NetworkId: d.Id(),
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutDelete))
	defer cancel()

	client := vpcsdk.NewNetworkClient(config.SDK)

	op, err := client.Delete(ctx, req)
	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Network %q", d.Get("name").(string)))
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return err
	}

	log.Printf("[DEBUG] Finished deleting Network %q", d.Id())
	return nil
}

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

const YandexVPCGatewayDefaultTimeout = 1 * time.Minute

func ResourceYandexVPCGateway() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a gateway within the Yandex Cloud. For more information, see [the official documentation](https://yandex.cloud/docs/vpc/concepts/gateways).\n\n* How-to Guides\n  * [Cloud Networking](https://yandex.cloud/docs/vpc/).\n",

		Create: resourceYandexVPCGatewayCreate,
		Read:   resourceYandexVPCGatewayRead,
		Update: resourceYandexVPCGatewayUpdate,
		Delete: resourceYandexVPCGatewayDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(YandexVPCGatewayDefaultTimeout),
			Update: schema.DefaultTimeout(YandexVPCGatewayDefaultTimeout),
			Delete: schema.DefaultTimeout(YandexVPCGatewayDefaultTimeout),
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

			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},

			"shared_egress_gateway": {
				Type:        schema.TypeList,
				Description: "Shared egress gateway configuration. Currently empty.",
				MaxItems:    1,
				Optional:    true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{},
				},
				ForceNew: true,
			},
		},
	}

}

func resourceYandexVPCGatewayCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return fmt.Errorf("Error expanding labels while creating gateway: %s", err)
	}

	folderID, err := sdkcommon.GetFolderID(d, config)
	if err != nil {
		return fmt.Errorf("Error getting folder ID while creating gateway: %s", err)
	}

	req := vpc.CreateGatewayRequest{
		FolderId:    folderID,
		Name:        d.Get("name").(string),
		Description: d.Get("description").(string),
		Labels:      labels,
	}

	if d.Get("shared_egress_gateway") != nil {
		req.Gateway = &vpc.CreateGatewayRequest_SharedEgressGatewaySpec{
			SharedEgressGatewaySpec: &vpc.SharedEgressGatewaySpec{},
		}
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutCreate))
	defer cancel()

	client := vpcsdk.NewGatewayClient(config.SDK)

	op, err := client.Create(ctx, &req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to create VPC Gateway: %s", err)
	}

	md := op.Metadata()
	d.SetId(md.GatewayId)

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error while waiting operation to create gateway: %s", err)
	}

	return resourceYandexVPCGatewayRead(d, meta)
}

func resourceYandexVPCGatewayRead(d *schema.ResourceData, meta interface{}) error {
	return yandexVPCGatewayRead(d, meta, d.Id())
}

func yandexVPCGatewayRead(d *schema.ResourceData, meta interface{}, id string) error {
	config := meta.(*providerconfig.Config)

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutRead))
	defer cancel()

	client := vpcsdk.NewGatewayClient(config.SDK)

	gateway, err := client.Get(ctx, &vpc.GetGatewayRequest{
		GatewayId: id,
	})

	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("VPC Gateway %q", d.Get("name").(string)))
	}

	d.Set("created_at", sdkcommon.GetTimestamp(gateway.CreatedAt))
	d.Set("name", gateway.Name)
	d.Set("folder_id", gateway.FolderId)
	d.Set("description", gateway.Description)

	sharedEgressGateway := flattenSharedEgressGateway(gateway.GetSharedEgressGateway())
	if err := d.Set("shared_egress_gateway", sharedEgressGateway); err != nil {
		return err
	}

	return d.Set("labels", gateway.Labels)
}

func resourceYandexVPCGatewayUpdate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	d.Partial(true)

	req := &vpc.UpdateGatewayRequest{
		GatewayId:  d.Id(),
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

	client := vpcsdk.NewGatewayClient(config.SDK)

	op, err := client.Update(ctx, req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to update VPC Gateway %q: %s", d.Id(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error updating VPC Gateway %q: %s", d.Id(), err)
	}

	d.Partial(false)

	return resourceYandexVPCGatewayRead(d, meta)
}

func resourceYandexVPCGatewayDelete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	log.Printf("[DEBUG] Deleting VPC Gateway %q", d.Id())

	req := &vpc.DeleteGatewayRequest{
		GatewayId: d.Id(),
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutDelete))
	defer cancel()

	client := vpcsdk.NewGatewayClient(config.SDK)

	op, err := client.Delete(ctx, req)
	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("VPC Gateway %q", d.Get("name").(string)))
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return err
	}

	log.Printf("[DEBUG] Finished deleting VPC Gateway %q", d.Id())
	return nil
}

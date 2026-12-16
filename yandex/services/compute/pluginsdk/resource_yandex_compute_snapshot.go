package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"google.golang.org/genproto/protobuf/field_mask"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	computesdk "github.com/yandex-cloud/go-sdk/v2/services/compute/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

const yandexComputeSnapshotDefaultTimeout = 20 * time.Minute

func ResourceYandexComputeSnapshot() *schema.Resource {
	return &schema.Resource{
		Description: "Creates a new snapshot of a disk. For more information, see [the official documentation](https://yandex.cloud/docs/compute/concepts/snapshot).",

		Create: resourceYandexComputeSnapshotCreate,
		Read:   resourceYandexComputeSnapshotRead,
		Update: resourceYandexComputeSnapshotUpdate,
		Delete: resourceYandexComputeSnapshotDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(yandexComputeSnapshotDefaultTimeout),
			Update: schema.DefaultTimeout(yandexComputeSnapshotDefaultTimeout),
			Delete: schema.DefaultTimeout(yandexComputeSnapshotDefaultTimeout),
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"source_disk_id": {
				Type:        schema.TypeString,
				Description: "ID of the disk to create a snapshot from.",
				Required:    true,
				ForceNew:    true,
			},

			"name": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["name"],
				Optional:    true,
				Default:     "",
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
				Elem:        &schema.Schema{Type: schema.TypeString},
				Set:         schema.HashString,
			},

			"disk_size": {
				Type:        schema.TypeInt,
				Description: "Size of the disk when the snapshot was created, specified in GB.",
				Computed:    true,
			},

			"storage_size": {
				Type:        schema.TypeInt,
				Description: "Size of the snapshot, specified in GB.",
				Computed:    true,
			},

			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},

			"hardware_generation": {
				Type:        schema.TypeList,
				Description: "Hardware generation and its features, which will be applied to the instance when this snapshot is used as a boot disk source. Provide this property if you wish to override this value, which otherwise is inherited from the source.",
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"generation2_features": {
							Type:        schema.TypeList,
							Description: "A newer hardware generation, which always uses `PCI_TOPOLOGY_V2` and UEFI boot.",
							MaxItems:    1,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{},
							},
							Optional: true,
							ForceNew: true,
							Computed: true,
						},

						"legacy_features": {
							Type:        schema.TypeList,
							Description: "Defines the first known hardware generation and its features.",
							MaxItems:    1,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"pci_topology": {
										Type:         schema.TypeString,
										Description:  "A variant of PCI topology, one of `PCI_TOPOLOGY_V1` or `PCI_TOPOLOGY_V2`.",
										Optional:     true,
										ForceNew:     true,
										Computed:     true,
										ValidateFunc: sdkcommon.ValidateParsableValue(parseComputePCITopology),
									},
								},
							},
							Optional: true,
							ForceNew: true,
							Computed: true,
						},
					},
				},
				Optional: true,
				ForceNew: true,
				Computed: true,
			},
		},
	}

}

func resourceYandexComputeSnapshotCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	folderID, err := sdkcommon.GetFolderID(d, config)
	if err != nil {
		return fmt.Errorf("Error getting folder ID while creating snapshot: %s", err)
	}

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return fmt.Errorf("Error expanding labels while creating snapshot: %s", err)
	}

	hardwareGeneration, err := expandHardwareGeneration(d)
	if err != nil {
		return fmt.Errorf("Error expanding hardware generation while creating snapshot: %s", err)
	}

	req := compute.CreateSnapshotRequest{
		FolderId:           folderID,
		DiskId:             d.Get("source_disk_id").(string),
		Name:               d.Get("name").(string),
		Description:        d.Get("description").(string),
		Labels:             labels,
		HardwareGeneration: hardwareGeneration,
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutCreate))
	defer cancel()

	op, err := computesdk.NewSnapshotClient(config.SDK).Create(ctx, &req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to create snapshot: %s", err)
	}

	md := op.Metadata()
	d.SetId(md.SnapshotId)

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error while waiting operation to create snapshot: %s", err)
	}

	return resourceYandexComputeSnapshotRead(d, meta)
}

func resourceYandexComputeSnapshotRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	snapshot, err := computesdk.NewSnapshotClient(config.SDK).Get(config.Context(), &compute.GetSnapshotRequest{
		SnapshotId: d.Id(),
	})

	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Snapshot %q", d.Get("name").(string)))
	}

	hardwareGeneration, err := flattenComputeHardwareGeneration(snapshot.HardwareGeneration)
	if err != nil {
		return err
	}

	d.Set("created_at", sdkcommon.GetTimestamp(snapshot.CreatedAt))
	d.Set("name", snapshot.Name)
	d.Set("folder_id", snapshot.FolderId)
	d.Set("description", snapshot.Description)
	d.Set("disk_size", sdkcommon.ToGigabytes(snapshot.DiskSize))
	d.Set("storage_size", sdkcommon.ToGigabytes(snapshot.StorageSize))
	d.Set("source_disk_id", snapshot.SourceDiskId)

	if err := d.Set("hardware_generation", hardwareGeneration); err != nil {
		return err
	}

	return d.Set("labels", snapshot.Labels)
}

func resourceYandexComputeSnapshotUpdate(d *schema.ResourceData, meta interface{}) error {
	d.Partial(true)

	labelPropName := "labels"
	if d.HasChange(labelPropName) {
		labelsProp, err := sdkcommon.ExpandLabels(d.Get(labelPropName))
		if err != nil {
			return err
		}

		req := &compute.UpdateSnapshotRequest{
			SnapshotId: d.Id(),
			Labels:     labelsProp,
			UpdateMask: &field_mask.FieldMask{
				Paths: []string{labelPropName},
			},
		}

		err = makeSnapshotUpdateRequest(req, d, meta)
		if err != nil {
			return err
		}

	}

	namePropName := "name"
	if d.HasChange(namePropName) {
		req := &compute.UpdateSnapshotRequest{
			SnapshotId: d.Id(),
			Name:       d.Get(namePropName).(string),
			UpdateMask: &field_mask.FieldMask{
				Paths: []string{namePropName},
			},
		}

		err := makeSnapshotUpdateRequest(req, d, meta)
		if err != nil {
			return err
		}

	}

	descPropName := "description"
	if d.HasChange(descPropName) {
		req := &compute.UpdateSnapshotRequest{
			SnapshotId:  d.Id(),
			Description: d.Get(descPropName).(string),
			UpdateMask: &field_mask.FieldMask{
				Paths: []string{descPropName},
			},
		}

		err := makeSnapshotUpdateRequest(req, d, meta)
		if err != nil {
			return err
		}

	}

	d.Partial(false)

	return resourceYandexComputeSnapshotRead(d, meta)
}

func resourceYandexComputeSnapshotDelete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	log.Printf("[DEBUG] Deleting Snapshot %q", d.Id())

	req := &compute.DeleteSnapshotRequest{
		SnapshotId: d.Id(),
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutDelete))
	defer cancel()

	op, err := computesdk.NewSnapshotClient(config.SDK).Delete(ctx, req)
	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Snapshot %q", d.Get("name").(string)))
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return err
	}

	log.Printf("[DEBUG] Finished deleting Snapshot %q", d.Id())
	return nil
}

func makeSnapshotUpdateRequest(req *compute.UpdateSnapshotRequest, d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutUpdate))
	defer cancel()

	op, err := computesdk.NewSnapshotClient(config.SDK).Update(ctx, req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to update Snapshot %q: %s", d.Id(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error updating Snapshot %q: %s", d.Id(), err)
	}

	return nil
}

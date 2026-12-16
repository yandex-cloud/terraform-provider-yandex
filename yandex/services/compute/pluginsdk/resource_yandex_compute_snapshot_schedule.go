package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"google.golang.org/protobuf/types/known/durationpb"
	fieldmaskpb "google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	computesdk "github.com/yandex-cloud/go-sdk/v2/services/compute/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

const yandexComputeSnapshotScheduleDefaultTimeout = 5 * time.Minute

func ResourceYandexComputeSnapshotSchedule() *schema.Resource {
	return &schema.Resource{
		Description: "Creates a new snapshot schedule. For more information, see [the official documentation](https://yandex.cloud/docs/compute/concepts/snapshot-schedule).",

		CreateContext: resourceYandexComputeSnapshotScheduleCreate,
		ReadContext:   resourceYandexComputeSnapshotScheduleRead,
		UpdateContext: resourceYandexComputeSnapshotScheduleUpdate,
		DeleteContext: resourceYandexComputeSnapshotScheduleDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(yandexComputeSnapshotScheduleDefaultTimeout),
			Update: schema.DefaultTimeout(yandexComputeSnapshotScheduleDefaultTimeout),
			Delete: schema.DefaultTimeout(yandexComputeSnapshotScheduleDefaultTimeout),
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},

			"description": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["description"],
				Optional:    true,
			},

			"disk_ids": {
				Type:        schema.TypeSet,
				Description: "IDs of the disk for snapshot schedule.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
				Optional: true,
				Computed: true,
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
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
				Set:      schema.HashString,
				Optional: true,
			},

			"name": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["name"],
				Optional:    true,
			},

			"retention_period": {
				Type:        schema.TypeString,
				Description: "Time duration applied to snapshots created by this snapshot schedule. This is a signed sequence of decimal numbers, each with optional fraction and a unit suffix. Valid time units are `ns`, `us` (or `µs`), `ms`, `s`, `m`, `h`. Examples: `300ms`, `1.5h` or `2h45m`.",
				Optional:    true,
			},

			"schedule_policy": {
				Type:        schema.TypeList,
				Description: "Schedule policy of the snapshot schedule.",
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"expression": {
							Type:        schema.TypeString,
							Description: "Cron expression to schedule snapshots (in cron format `\" * ****\"`).",
							Optional:    true,
						},

						"start_at": {
							Type:        schema.TypeString,
							Description: "Time to start the snapshot schedule (in format RFC3339 `2006-01-02T15:04:05Z07:00`). If empty current time will be used. Unlike an `expression` that specifies regularity rules, the `start_at` parameter determines from what point these rules will be applied.",
							Optional:    true,
							Computed:    true,
						},
					},
				},
				Optional: true,
				Computed: true,
			},

			"snapshot_count": {
				Type:        schema.TypeInt,
				Description: "Maximum number of snapshots for every disk of the snapshot schedule.",
				Optional:    true,
			},

			"snapshot_spec": {
				Type:        schema.TypeList,
				Description: "Additional attributes for snapshots created by this snapshot schedule.",
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"description": {
							Type:        schema.TypeString,
							Description: "Description to assign to snapshots created by this snapshot schedule.",
							Optional:    true,
						},

						"labels": {
							Type:        schema.TypeMap,
							Description: "A set of key/value label pairs to assign to snapshots created by this snapshot schedule.",
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Set:      schema.HashString,
							Optional: true,
						},
					},
				},
				Optional: true,
				Computed: true,
			},

			"status": {
				Type:        schema.TypeString,
				Description: "The status of the snapshot schedule.",
				Computed:    true,
			},
		},
	}

}

func resourceYandexComputeSnapshotScheduleCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*providerconfig.Config)

	folderID, err := sdkcommon.GetFolderID(d, config)
	if err != nil {
		return diag.FromErr(err)
	}

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return diag.FromErr(err)
	}

	schedulePolicy, err := expandSnapshotScheduleSchedulePolicy(d)
	if err != nil {
		return diag.FromErr(err)
	}

	snapshotSpec, err := expandSnapshotScheduleSnapshotSpec(d)
	if err != nil {
		return diag.FromErr(err)
	}

	diskIDs := sdkcommon.ConvertStringSet(d.Get("disk_ids").(*schema.Set))

	req := &compute.CreateSnapshotScheduleRequest{
		FolderId:       folderID,
		Name:           d.Get("name").(string),
		Description:    d.Get("description").(string),
		Labels:         labels,
		SchedulePolicy: schedulePolicy,
		SnapshotSpec:   snapshotSpec,
		DiskIds:        diskIDs,
	}

	if v, ok := d.GetOk("retention_period"); ok {
		retentionPeriod, err := time.ParseDuration(v.(string))
		if err != nil {
			return diag.FromErr(err)
		}

		req.SetRetentionPeriod(durationpb.New(retentionPeriod))
	}

	if v, ok := d.GetOk("snapshot_count"); ok {
		req.SetSnapshotCount(int64(v.(int)))
	}

	op, err := computesdk.NewSnapshotScheduleClient(config.SDK).Create(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}

	md := op.Metadata()
	d.SetId(md.SnapshotScheduleId)

	_, err = op.Wait(ctx)
	if err != nil {
		return diag.FromErr(err)
	}

	return resourceYandexComputeSnapshotScheduleRead(ctx, d, meta)
}

func resourceYandexComputeSnapshotScheduleRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*providerconfig.Config)

	schedule, err := computesdk.NewSnapshotScheduleClient(config.SDK).Get(config.Context(), &compute.GetSnapshotScheduleRequest{
		SnapshotScheduleId: d.Id(),
	})
	if err != nil {
		return diag.FromErr(err)
	}

	var diskIDs []string
	var token string
	for {
		resp, err := computesdk.NewSnapshotScheduleClient(config.SDK).ListDisks(config.Context(), &compute.ListSnapshotScheduleDisksRequest{
			SnapshotScheduleId: d.Id(),
			PageToken:          token,
		})
		if err != nil {
			return diag.FromErr(err)
		}
		for _, d := range resp.Disks {
			diskIDs = append(diskIDs, d.Id)
		}

		token = resp.NextPageToken
		if token == "" {
			break
		}
	}

	policy, err := FlattenSnapshotScheduleSchedulePolicy(schedule.GetSchedulePolicy())
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("schedule_policy", policy); err != nil {
		return diag.FromErr(err)
	}

	snapshotSpec, err := FlattenSnapshotScheduleSnapshotSpec(schedule.GetSnapshotSpec())
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("snapshot_spec", snapshotSpec); err != nil {
		return diag.FromErr(err)
	}

	d.Set("folder_id", schedule.FolderId)
	d.Set("created_at", sdkcommon.GetTimestamp(schedule.CreatedAt))
	d.Set("name", schedule.Name)
	d.Set("description", schedule.Description)
	d.Set("status", strings.ToLower(schedule.Status.String()))

	d.Set("retention_period", sdkcommon.FormatDuration(schedule.GetRetentionPeriod()))
	d.Set("snapshot_count", int(schedule.GetSnapshotCount()))

	d.Set("disk_ids", diskIDs)

	if err := d.Set("labels", schedule.Labels); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func resourceYandexComputeSnapshotScheduleUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var resourceYcpComputeSnapshotScheduleUpdateFieldsMap = map[string]string{
		"name":                         "name",
		"description":                  "description",
		"labels":                       "labels",
		"schedule_policy.0.start_at":   "schedule_policy.start_at",
		"schedule_policy.0.expression": "schedule_policy.expression",
		"retention_period":             "retention_period",
		"snapshot_count":               "snapshot_count",
		"snapshot_spec.0.description":  "snapshot_spec.description",
		"snapshot_spec.0.labels":       "snapshot_spec.labels",
	}

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return diag.FromErr(err)
	}

	schedulePolicy, err := expandSnapshotScheduleSchedulePolicy(d)
	if err != nil {
		return diag.FromErr(err)
	}

	snapshotSpec, err := expandSnapshotScheduleSnapshotSpec(d)
	if err != nil {
		return diag.FromErr(err)
	}

	req := &compute.UpdateSnapshotScheduleRequest{
		SnapshotScheduleId: d.Id(),
		Name:               d.Get("name").(string),
		Description:        d.Get("description").(string),
		Labels:             labels,
		SchedulePolicy:     schedulePolicy,
		SnapshotSpec:       snapshotSpec,
	}

	if v, ok := d.GetOk("retention_period"); ok {
		updateSnapshotScheduleRequestRetentionPeriod, err := time.ParseDuration(v.(string))
		if err != nil {
			return diag.FromErr(err)
		}

		req.SetRetentionPeriod(durationpb.New(updateSnapshotScheduleRequestRetentionPeriod))
	}

	if v, ok := d.GetOk("snapshot_count"); ok {
		req.SetSnapshotCount(int64(v.(int)))
	}

	updatePath := sdkcommon.GenerateFieldMasks(d, resourceYcpComputeSnapshotScheduleUpdateFieldsMap)
	req.UpdateMask = &fieldmaskpb.FieldMask{Paths: updatePath}

	if err := makeSnapshotScheduleUpdateRequest(ctx, req, d, meta); err != nil {
		return diag.FromErr(err)
	}

	return resourceYandexComputeSnapshotScheduleRead(ctx, d, meta)
}

func resourceYandexComputeSnapshotScheduleDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*providerconfig.Config)

	log.Printf("[DEBUG] Deleting SnapshotSchedule %q", d.Id())

	req := &compute.DeleteSnapshotScheduleRequest{
		SnapshotScheduleId: d.Id(),
	}

	op, err := computesdk.NewSnapshotScheduleClient(config.SDK).Delete(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[DEBUG] Finished deleting SnapshotSchedule %q", d.Id())
	return nil
}

func makeSnapshotScheduleUpdateRequest(ctx context.Context, req *compute.UpdateSnapshotScheduleRequest, d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	log.Printf("[DEBUG] Updating SnapshotSchedule %q", d.Id())

	op, err := computesdk.NewSnapshotScheduleClient(config.SDK).Update(ctx, req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to update SnapshotSchedule %q: %s", d.Id(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error updating SnapshotSchedule %q: %s", d.Id(), err)
	}

	if err := updateSnapshotScheduleDisks(ctx, d, meta); err != nil {
		return fmt.Errorf("Error updating SnapshotScheduleDisks %q: %s", d.Id(), err)
	}

	log.Printf("[DEBUG] Finished updating SnapshotSchedule %q", d.Id())
	return nil
}

func updateSnapshotScheduleDisks(ctx context.Context, d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	oldDisks := make(map[string]bool)
	var token string
	for {
		resp, err := computesdk.NewSnapshotScheduleClient(config.SDK).ListDisks(ctx, &compute.ListSnapshotScheduleDisksRequest{
			SnapshotScheduleId: d.Id(),
			PageToken:          token,
		})
		if err != nil {
			return fmt.Errorf("Failed to get snapshot schedule disks: %v", err)
		}
		for _, d := range resp.Disks {
			oldDisks[d.Id] = true
		}

		token = resp.NextPageToken
		if token == "" {
			break
		}
	}

	newDisks := make(map[string]bool)
	for _, d := range sdkcommon.ConvertStringSet(d.Get("disk_ids").(*schema.Set)) {
		newDisks[d] = true
	}

	req := MakeUpdateSnapshotScheduleDisksRequest(oldDisks, newDisks)
	req.SnapshotScheduleId = d.Id()

	if len(req.Add) == 0 && len(req.Remove) == 0 {
		return nil
	}

	log.Printf("[DEBUG] Updating SnapshotSchedule disks %q", d.Id())

	op, err := computesdk.NewSnapshotScheduleClient(config.SDK).UpdateDisks(ctx, req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to update SnapshotSchedule disks %q: %s", d.Id(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error updating SnapshotSchedule disks %q: %s", d.Id(), err)
	}

	log.Printf("[DEBUG] Finished updating SnapshotSchedule disks %q", d.Id())
	return nil
}

func MakeUpdateSnapshotScheduleDisksRequest(oldDisks, newDisks map[string]bool) *compute.UpdateSnapshotScheduleDisksRequest {
	req := &compute.UpdateSnapshotScheduleDisksRequest{}

	// remove old disks
	for disk := range oldDisks {
		if newDisks[disk] {
			continue
		}
		req.Remove = append(req.Remove, disk)
	}

	// add new disks
	for disk := range newDisks {
		if oldDisks[disk] {
			continue
		}
		req.Add = append(req.Add, disk)
	}

	return req
}

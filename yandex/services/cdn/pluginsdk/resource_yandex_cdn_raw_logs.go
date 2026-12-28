package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/cdn/v1"
	cdnsdk "github.com/yandex-cloud/go-sdk/v2/services/cdn/v1"
	"google.golang.org/grpc/codes"

	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

const (
	yandexCDNRawLogsDefaultTimeout       = 5 * time.Minute
	yandexCDNRawLogsNotFoundRetryTimeout = 1 * time.Minute
)

func resourceYandexCDNRawLogsSchema() *schema.Resource {
	return &schema.Resource{
		Description: "Allows management of raw log export to Object Storage for a [Yandex Cloud CDN Resource](https://yandex.cloud/docs/cdn/concepts/resource).",

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"resource_id": {
				Type:        schema.TypeString,
				Description: "ID of the CDN resource to manage raw log export for.",
				Required:    true,
				ForceNew:    true,

				ValidateDiagFunc: validation.ToDiagFunc(validation.All(
					validation.NoZeroValues,
					validation.StringLenBetween(1, 50),
				)),
			},
			"bucket_name": {
				Type:        schema.TypeString,
				Description: "Destination Object Storage bucket name for raw logs. The user must be the owner of the bucket.",
				Required:    true,

				ValidateDiagFunc: validation.ToDiagFunc(validation.All(
					validation.NoZeroValues,
					validation.StringLenBetween(1, 1024),
				)),
			},
			"file_prefix": {
				Type:        schema.TypeString,
				Description: "Prefix for each log object name in the bucket (for example, `logs`). Must not end with `/`.",
				Optional:    true,
				Default:     "",

				ValidateDiagFunc: validation.ToDiagFunc(validation.All(
					validation.StringLenBetween(0, 50),
					validation.StringDoesNotMatch(regexp.MustCompile(`/$`), "must not end with '/'"),
				)),
			},
			"bucket_region": {
				Type:        schema.TypeString,
				Description: "Bucket region. Optional and may be left blank.",
				Optional:    true,
				Default:     "",

				ValidateDiagFunc: validation.ToDiagFunc(validation.StringLenBetween(0, 50)),
			},
			"status": {
				Type:        schema.TypeString,
				Description: "Current status of raw logs export. Possible values: `RAW_LOGS_STATUS_UNSPECIFIED`, `RAW_LOGS_STATUS_NOT_ACTIVATED`, `RAW_LOGS_STATUS_OK`, `RAW_LOGS_STATUS_FAILED`, `RAW_LOGS_STATUS_PENDING`.",
				Computed:    true,
			},
		},
	}
}

func ResourceYandexCDNRawLogs() *schema.Resource {
	resource := &cdnRawLogs{}

	resourceSchema := resourceYandexCDNRawLogsSchema()

	resourceSchema.CreateContext = resource.Create
	resourceSchema.ReadContext = resource.Read
	resourceSchema.UpdateContext = resource.Update
	resourceSchema.DeleteContext = resource.Delete

	resourceSchema.Importer = &schema.ResourceImporter{
		StateContext: schema.ImportStatePassthroughContext,
	}

	resourceSchema.Timeouts = &schema.ResourceTimeout{
		Create: schema.DefaultTimeout(yandexCDNRawLogsDefaultTimeout),
		Read:   schema.DefaultTimeout(yandexCDNRawLogsDefaultTimeout),
		Update: schema.DefaultTimeout(yandexCDNRawLogsDefaultTimeout),
		Delete: schema.DefaultTimeout(yandexCDNRawLogsDefaultTimeout),
	}

	return resourceSchema
}

type cdnRawLogs struct{}

func expandCDNRawLogsSettings(d *schema.ResourceData) *cdn.RawLogsSettings {
	return &cdn.RawLogsSettings{
		BucketName:   d.Get("bucket_name").(string),
		BucketRegion: d.Get("bucket_region").(string),
		FilePrefix:   d.Get("file_prefix").(string),
	}
}

func (c *cdnRawLogs) Create(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	config := meta.(*providerconfig.Config)
	resourceID := d.Get("resource_id").(string)

	log.Printf("[DEBUG] Activating CDN Raw Logs for resource %q", resourceID)

	client := cdnsdk.NewRawLogsClient(config.SDK)

	// Bound transient NotFound retries separately from TimeoutCreate so a
	// permanently missing resource_id fails fast while a slow valid operation
	// still gets the full create timeout.
	notFoundRetryDeadline := time.Now().Add(yandexCDNRawLogsNotFoundRetryTimeout)

	var activateErr, waitErr error
	retryErr := retry.RetryContext(ctx, d.Timeout(schema.TimeoutCreate), func() *retry.RetryError {
		activateErr, waitErr = nil, nil

		operation, err := client.Activate(ctx, &cdn.ActivateRawLogsRequest{
			ResourceId: resourceID,
			Settings:   expandCDNRawLogsSettings(d),
		})
		if err != nil {
			if sdkcommon.IsStatusWithCode(err, codes.NotFound) && time.Now().Before(notFoundRetryDeadline) {
				log.Printf("[WARN] CDN Raw Logs activation for resource %q returned NotFound, retrying: %s", resourceID, err)
				activateErr = err
				return retry.RetryableError(err)
			}
			activateErr = err
			return retry.NonRetryableError(err)
		}

		if _, err := operation.Wait(ctx); err != nil {
			// The live API reports a freshly created CDN resource as not found
			// for a short time (`operation failed: rpc error: code = NotFound
			// desc = entity not found`), so retry that transient NotFound.
			if sdkcommon.IsStatusWithCode(err, codes.NotFound) &&
				strings.Contains(strings.ToLower(err.Error()), "entity not found") &&
				time.Now().Before(notFoundRetryDeadline) {
				waitErr = err
				return retry.RetryableError(err)
			}
			// Do not retry other NotFound errors returned by the operation: the
			// API reports a missing destination bucket this way (for example,
			// `operation failed: rpc error: code = NotFound desc = bucket not found`).
			waitErr = err
			return retry.NonRetryableError(err)
		}
		return nil
	})
	if retryErr != nil {
		if activateErr != nil {
			// The live Cloud CDN API treats Activate as an idempotent upsert,
			// replaces all settings, and returns OK for already-active raw logs,
			// so it does not return these codes in practice. Keep the import
			// hint as a defensive fallback for API variants that report a
			// conflict.
			if sdkcommon.IsStatusWithCode(activateErr, codes.AlreadyExists) || sdkcommon.IsStatusWithCode(activateErr, codes.FailedPrecondition) {
				return diag.Errorf(
					"error while requesting API to activate CDN Raw Logs for resource %q: %s (if raw logs are already activated, import the existing configuration with `terraform import yandex_cdn_raw_logs.<name> %s`)",
					resourceID,
					activateErr,
					resourceID,
				)
			}
			return diag.Errorf("error while requesting API to activate CDN Raw Logs for resource %q: %s", resourceID, activateErr)
		}
		if waitErr != nil {
			return diag.Errorf("error waiting for CDN Raw Logs activation for resource %q: %s", resourceID, waitErr)
		}
		return diag.Errorf("error while requesting API to activate CDN Raw Logs for resource %q: %s", resourceID, retryErr)
	}

	d.SetId(resourceID)
	log.Printf("[DEBUG] Completed activating CDN Raw Logs for resource %q", resourceID)

	return c.Read(ctx, d, meta)
}

func (*cdnRawLogs) Read(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	config := meta.(*providerconfig.Config)
	resourceID := d.Id()

	log.Printf("[DEBUG] Reading CDN Raw Logs for resource %q", resourceID)

	client := cdnsdk.NewRawLogsClient(config.SDK)

	resp, err := client.Get(ctx, &cdn.GetRawLogsRequest{
		ResourceId: resourceID,
	})
	if err != nil {
		return diag.FromErr(sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("CDN Raw Logs for resource %q", resourceID)))
	}

	status := resp.GetStatus()
	if status == cdn.RawLogsStatus_RAW_LOGS_STATUS_NOT_ACTIVATED {
		log.Printf("[WARN] Removing CDN Raw Logs for resource %q from state because status is %s", resourceID, status.String())
		d.SetId("")
		return nil
	}

	if err := d.Set("resource_id", resourceID); err != nil {
		return diag.Errorf("error setting resource_id for CDN Raw Logs (%s): %s", resourceID, err)
	}
	if err := d.Set("status", status.String()); err != nil {
		return diag.Errorf("error setting status for CDN Raw Logs (%s): %s", resourceID, err)
	}

	settings := resp.GetSettings()
	if err := d.Set("bucket_name", settings.GetBucketName()); err != nil {
		return diag.Errorf("error setting bucket_name for CDN Raw Logs (%s): %s", resourceID, err)
	}
	if err := d.Set("bucket_region", settings.GetBucketRegion()); err != nil {
		return diag.Errorf("error setting bucket_region for CDN Raw Logs (%s): %s", resourceID, err)
	}
	if err := d.Set("file_prefix", settings.GetFilePrefix()); err != nil {
		return diag.Errorf("error setting file_prefix for CDN Raw Logs (%s): %s", resourceID, err)
	}

	log.Printf("[DEBUG] Completed reading CDN Raw Logs for resource %q (status: %s)", resourceID, status.String())

	if status == cdn.RawLogsStatus_RAW_LOGS_STATUS_FAILED {
		return diag.Diagnostics{
			{
				Severity: diag.Warning,
				Summary:  fmt.Sprintf("CDN Raw Logs export for resource %q is in FAILED state", resourceID),
				Detail:   "The CDN provider failed to store raw logs in the configured Object Storage bucket. Verify the bucket exists, permissions are configured, and settings are valid.",
			},
		}
	}

	return nil
}

func (c *cdnRawLogs) Update(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	if !d.HasChanges("bucket_name", "bucket_region", "file_prefix") {
		return nil
	}

	config := meta.(*providerconfig.Config)
	resourceID := d.Id()

	log.Printf("[DEBUG] Updating CDN Raw Logs for resource %q", resourceID)

	client := cdnsdk.NewRawLogsClient(config.SDK)

	settings := expandCDNRawLogsSettings(d)
	// UpdateRawLogs ignores an empty file_prefix, so clearing a previously set
	// prefix requires Activate, which replaces the full settings object.
	if d.HasChange("file_prefix") && settings.GetFilePrefix() == "" {
		operation, err := client.Activate(ctx, &cdn.ActivateRawLogsRequest{
			ResourceId: resourceID,
			Settings:   settings,
		})
		if err != nil {
			return diag.Errorf("error while requesting API to clear file_prefix for CDN Raw Logs of resource %q: %s", resourceID, err)
		}

		if _, err := operation.Wait(ctx); err != nil {
			return diag.Errorf("error waiting for CDN Raw Logs update for resource %q: %s", resourceID, err)
		}
	} else {
		operation, err := client.Update(ctx, &cdn.UpdateRawLogsRequest{
			ResourceId: resourceID,
			Settings:   settings,
		})
		if err != nil {
			return diag.Errorf("error while requesting API to update CDN Raw Logs for resource %q: %s", resourceID, err)
		}

		if _, err := operation.Wait(ctx); err != nil {
			return diag.Errorf("error waiting for CDN Raw Logs update for resource %q: %s", resourceID, err)
		}
	}

	log.Printf("[DEBUG] Completed updating CDN Raw Logs for resource %q", resourceID)

	return c.Read(ctx, d, meta)
}

func (*cdnRawLogs) Delete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	config := meta.(*providerconfig.Config)
	resourceID := d.Id()

	log.Printf("[DEBUG] Deactivating CDN Raw Logs for resource %q", resourceID)

	client := cdnsdk.NewRawLogsClient(config.SDK)

	operation, err := client.Deactivate(ctx, &cdn.DeactivateRawLogsRequest{
		ResourceId: resourceID,
	})
	if err != nil {
		// The live API returns success for already-deactivated raw logs
		// (idempotent Deactivate). NotFound is kept as a defensive fallback
		// for a missing CDN resource or API variants that report it.
		if sdkcommon.IsStatusWithCode(err, codes.NotFound) {
			log.Printf("[WARN] CDN Raw Logs for resource %q not found during deactivation; removing from state", resourceID)
			d.SetId("")
			return nil
		}
		return diag.Errorf("error while requesting API to deactivate CDN Raw Logs for resource %q: %s", resourceID, err)
	}

	if _, err := operation.Wait(ctx); err != nil {
		return diag.Errorf("error waiting for CDN Raw Logs deactivation for resource %q: %s", resourceID, err)
	}

	log.Printf("[DEBUG] Finished deactivating CDN Raw Logs for resource %q", resourceID)
	return nil
}

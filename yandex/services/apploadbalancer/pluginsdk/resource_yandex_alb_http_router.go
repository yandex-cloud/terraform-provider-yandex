package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/apploadbalancer/v1"
	albsdk "github.com/yandex-cloud/go-sdk/v2/services/apploadbalancer/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
	"google.golang.org/genproto/protobuf/field_mask"
)

const yandexALBHTTPRouterDefaultTimeout = 5 * time.Minute

func ResourceYandexALBHTTPRouter() *schema.Resource {
	return &schema.Resource{
		Description: "Creates an HTTP Router in the specified folder. For more information, see [the official documentation](https://yandex.cloud/docs/application-load-balancer/concepts/http-router).",
		Create:      resourceYandexALBHTTPRouterCreate,
		Read:        resourceYandexALBHTTPRouterRead,
		Update:      resourceYandexALBHTTPRouterUpdate,
		Delete:      resourceYandexALBHTTPRouterDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(yandexALBHTTPRouterDefaultTimeout),
			Update: schema.DefaultTimeout(yandexALBHTTPRouterDefaultTimeout),
			Delete: schema.DefaultTimeout(yandexALBHTTPRouterDefaultTimeout),
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"name": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["name"],
				Optional:    true,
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

			"route_options": routeOptions(),

			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},
		},
	}
}

func routeOptions() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Description: "Route options for the virtual host.",
		MaxItems:    1,
		Optional:    true,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"rbac": {
					Type:        schema.TypeList,
					Description: "RBAC configuration.",
					MaxItems:    1,
					Optional:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"action": {
								Type:             schema.TypeString,
								Default:          "allow",
								Optional:         true,
								DiffSuppressFunc: CaseInsensitive,
							},
							"principals": {
								Type:     schema.TypeList,
								MinItems: 1,
								Required: true,
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{
										"and_principals": {
											Type:     schema.TypeList,
											MinItems: 1,
											Required: true,
											Elem: &schema.Resource{
												Schema: map[string]*schema.Schema{
													"header": {
														Type:     schema.TypeList,
														MaxItems: 1,
														Optional: true,
														Elem: &schema.Resource{
															Schema: map[string]*schema.Schema{
																"name": {
																	Type:     schema.TypeString,
																	Required: true,
																},
																"value": stringMatch(),
															},
														},
													},
													"remote_ip": {
														Type:     schema.TypeString,
														Optional: true,
													},
													"any": {
														Type:     schema.TypeBool,
														Optional: true,
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
				"security_profile_id": {
					Type:        schema.TypeString,
					Description: "SWS profile ID.",
					Optional:    true,
				},
			},
		},
	}
}

func CaseInsensitive(_, old, new string, _ *schema.ResourceData) bool {
	return strings.EqualFold(old, new)
}

func resourceYandexALBHTTPRouterCreate(d *schema.ResourceData, meta interface{}) error {
	log.Printf("[DEBUG] Creating Application Http Router %q", d.Id())

	config := meta.(*providerconfig.Config)

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return fmt.Errorf("Error expanding labels while creating Application HTTP Router: %w", err)
	}

	folderID, err := sdkcommon.GetFolderID(d, config)
	if err != nil {
		return fmt.Errorf("Error getting folder ID while creating Application Http Router: %w", err)
	}

	req := apploadbalancer.CreateHttpRouterRequest{
		FolderId:    folderID,
		Name:        d.Get("name").(string),
		Description: d.Get("description").(string),
		Labels:      labels,
	}

	if _, ok := d.GetOk("route_options"); ok {
		ro, err := expandALBRouteOptions(d, "route_options.0.")
		if err != nil {
			return fmt.Errorf("Error expanding route options while creating Application HTTP Router: %w", err)
		}
		req.SetRouteOptions(ro)
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutCreate))
	defer cancel()

	client := albsdk.NewHttpRouterClient(config.SDK)

	op, err := client.Create(ctx, &req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to create Application Http Router: %w", err)
	}

	md := op.Metadata()
	d.SetId(md.HttpRouterId)

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error while waiting operation to create Application Http Router: %w", err)
	}

	log.Printf("[DEBUG] Finished creating Application Http Router %q", d.Id())
	return resourceYandexALBHTTPRouterRead(d, meta)
}

func resourceYandexALBHTTPRouterRead(d *schema.ResourceData, meta interface{}) error {
	log.Printf("[DEBUG] Reading Application Http Router %q", d.Id())
	config := meta.(*providerconfig.Config)

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutRead))
	defer cancel()

	client := albsdk.NewHttpRouterClient(config.SDK)

	router, err := client.Get(ctx, &apploadbalancer.GetHttpRouterRequest{
		HttpRouterId: d.Id(),
	})

	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Application Http Router %q", d.Get("name").(string)))
	}

	ro, err := flattenALBRouteOptions(router.GetRouteOptions())
	if err != nil {
		return err
	}

	d.Set("created_at", sdkcommon.GetTimestamp(router.CreatedAt))
	d.Set("name", router.Name)
	d.Set("folder_id", router.FolderId)
	d.Set("description", router.Description)
	d.Set("route_options", ro)

	log.Printf("[DEBUG] Finished reading Application Http Router %q", d.Id())
	return d.Set("labels", router.Labels)
}

func resourceYandexALBHTTPRouterUpdate(d *schema.ResourceData, meta interface{}) error {
	log.Printf("[DEBUG] Updating Application Http Router %q", d.Id())
	config := meta.(*providerconfig.Config)

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return err
	}

	req := &apploadbalancer.UpdateHttpRouterRequest{
		HttpRouterId: d.Id(),
		Name:         d.Get("name").(string),
		Description:  d.Get("description").(string),
		Labels:       labels,
	}

	if _, ok := d.GetOk("route_options"); ok {
		ro, err := expandALBRouteOptions(d, "route_options.0.")
		if err != nil {
			return fmt.Errorf("Error expanding route options while updating Application HTTP Router: %w", err)
		}
		req.SetRouteOptions(ro)
	}

	var updatePath []string
	for field, path := range resourceALBHTTPRouterUpdateFieldsMap {
		if d.HasChange(field) {
			updatePath = append(updatePath, path)
		}
	}

	sort.Strings(updatePath)
	req.UpdateMask = &field_mask.FieldMask{Paths: updatePath}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutUpdate))
	defer cancel()

	client := albsdk.NewHttpRouterClient(config.SDK)

	op, err := client.Update(ctx, req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to update Application Http Router %q: %w", d.Id(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error updating Application Http Router %q: %w", d.Id(), err)
	}

	log.Printf("[DEBUG] Finished updating Application Http Router %q", d.Id())

	return resourceYandexALBHTTPRouterRead(d, meta)
}

func resourceYandexALBHTTPRouterDelete(d *schema.ResourceData, meta interface{}) error {
	log.Printf("[DEBUG] Deleting Application Http Router %q", d.Id())
	config := meta.(*providerconfig.Config)

	req := &apploadbalancer.DeleteHttpRouterRequest{
		HttpRouterId: d.Id(),
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutDelete))
	defer cancel()

	client := albsdk.NewHttpRouterClient(config.SDK)

	op, err := client.Delete(ctx, req)
	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Application Http Router %q", d.Get("name").(string)))
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return err
	}

	log.Printf("[DEBUG] Finished deleting Application Http Router %q", d.Id())
	return nil
}

var resourceALBHTTPRouterUpdateFieldsMap = map[string]string{
	"name":        "name",
	"description": "description",
	"labels":      "labels",
}

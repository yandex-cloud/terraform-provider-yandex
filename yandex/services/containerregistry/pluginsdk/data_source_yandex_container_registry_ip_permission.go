package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/containerregistry/v1"
	sdkresolversv2 "github.com/yandex-cloud/go-sdk/v2/pkg/sdkresolvers"
	containerregistrysdk "github.com/yandex-cloud/go-sdk/v2/services/containerregistry/v1"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func DataSourceYandexContainerRegistryIPPermission() *schema.Resource {
	return &schema.Resource{
		Description: "Get information about a Yandex Container Registry IP Permission. For more information, see [the official documentation](https://yandex.cloud/docs/container-registry/operations/registry/registry-access).\n\n~> Either `registry_id` or `registry_name` must be specified.\n",

		ReadContext: dataSourceYandexContainerRegistryIPPermissionRead,

		Timeouts: &schema.ResourceTimeout{
			Default: schema.DefaultTimeout(15 * time.Minute),
		},

		Schema: map[string]*schema.Schema{
			"registry_name": {
				Type:          schema.TypeString,
				Description:   "The Name of specific Container Registry.",
				Optional:      true,
				Computed:      true,
				ConflictsWith: []string{"registry_id"},
			},

			"registry_id": {
				Type:          schema.TypeString,
				Description:   ResourceYandexContainerRegistryIPPermission().Schema["registry_id"].Description,
				Optional:      true,
				Computed:      true,
				ConflictsWith: []string{"registry_name"},
			},

			"push": {
				Type:        schema.TypeSet,
				Description: ResourceYandexContainerRegistryIPPermission().Schema["push"].Description,
				Set:         schema.HashString,
				Computed:    true,

				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},

			"pull": {
				Type:        schema.TypeSet,
				Description: ResourceYandexContainerRegistryIPPermission().Schema["pull"].Description,
				Set:         schema.HashString,
				Computed:    true,

				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
		},
	}
}

func dataSourceYandexContainerRegistryIPPermissionRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	registryId, err := resolveRegistryID(ctx, d, meta)
	if err != nil {
		return diag.FromErr(err)
	}

	config := meta.(*providerconfig.Config)
	client := containerregistrysdk.NewRegistryClient(config.SDK)

	listIPPermissionRequest := containerregistry.ListIpPermissionRequest{
		RegistryId: registryId,
	}
	listIPPermissionResponse, err := client.ListIpPermission(ctx, &listIPPermissionRequest)
	if err != nil {
		return diag.FromErr(err)
	}

	var (
		push []*containerregistry.IpPermission
		pull []*containerregistry.IpPermission
	)

	for _, v := range listIPPermissionResponse.GetPermissions() {
		switch v.Action {
		case containerregistry.IpPermission_PULL:
			pull = append(pull, v)
		case containerregistry.IpPermission_PUSH:
			push = append(push, v)
		}
	}

	log.Printf("[DEBUG] Got Container Registry IP Permissions: %v", stringifyContainerRegistryIPPermission(append(push, pull...)))

	d.Set("push", flattenContainerRegistryIPPermissionCIDRs(push))
	d.Set("pull", flattenContainerRegistryIPPermissionCIDRs(pull))
	d.SetId(registryId + ContainerRegistryIPPermissionIDSuffix)

	return nil
}

func resolveRegistryID(ctx context.Context, d *schema.ResourceData, meta interface{}) (string, error) {
	err := sdkcommon.CheckOneOf(d, "registry_id", "registry_name")
	if err != nil {
		return "", err
	}

	config := meta.(*providerconfig.Config)
	client := containerregistrysdk.NewRegistryClient(config.SDK)

	var registryID string
	rid, ok := d.GetOk("registry_id")
	if ok {
		registryID = rid.(string)
	} else {
		name, ok := d.GetOk("registry_name")
		if !ok {
			return "", fmt.Errorf("non empty registry_name should be provided")
		}

		folderID, err := sdkcommon.GetFolderID(d, config)
		if err != nil {
			return "", err
		}

		resolver := containerregistrysdk.RegistryResolver(name.(string), client, sdkresolversv2.FolderID(folderID))
		if err = resolver.Run(ctx); err != nil {
			return "", err
		}
		if err = resolver.Err(); err != nil {
			return "", fmt.Errorf("failed to resolve data source Container Registry by name: %v", err)
		}
		registryID = resolver.ID()
	}

	return registryID, nil
}

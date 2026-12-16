package pluginsdk

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/ydb/v1"
	ydbsdk "github.com/yandex-cloud/go-sdk/v2/services/ydb/v1"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func DataSourceYandexYDBDatabaseDedicated() *schema.Resource {
	dataSource := sdkcommon.ConvertResourceToDataSource(ResourceYandexYDBDatabaseDedicated())

	dataSource.Read = dataSourceYandexYDBDatabaseDedicatedRead

	dataSource.Description = "Get information about a Yandex Database (dedicated) cluster. For more information, see [the official documentation](https://yandex.cloud/docs/ydb/concepts/serverless_and_dedicated).\n\n~> If `database_id` is not specified `name` and `folder_id` will be used to designate Yandex Database cluster.\n"

	dataSource.Schema["name"].Optional = true
	dataSource.Schema["name"].Computed = false

	dataSource.Schema["folder_id"].Optional = true
	dataSource.Schema["folder_id"].Computed = false

	dataSource.Schema["deletion_protection"].Optional = true

	dataSource.Schema["database_id"] = &schema.Schema{
		Type:        schema.TypeString,
		Description: "ID of the Yandex Database cluster.",
		Optional:    true,
	}

	delete(dataSource.Schema, "sleep_after")

	return dataSource
}

func dataSourceYandexYDBDatabaseDedicatedRead(d *schema.ResourceData, meta interface{}) error {
	database, err := dataSourceYandexYDBDatabaseRead(d, meta)
	if err != nil {
		return err
	}

	return flattenYandexYDBDatabaseDedicated(d, database)
}

func dataSourceYandexYDBDatabaseRead(d *schema.ResourceData, meta interface{}) (*ydb.Database, error) {
	config := meta.(*providerconfig.Config)

	ctx, cancel := config.ContextWithTimeout(d.Timeout(schema.TimeoutRead))
	defer cancel()

	err := sdkcommon.CheckOneOf(d, "database_id", "name")
	if err != nil {
		return nil, err
	}

	databaseID := d.Get("database_id").(string)
	_, tgNameOk := d.GetOk("name")

	if tgNameOk {
		folderID, folderErr := sdkcommon.GetFolderID(d, config)
		if folderErr != nil {
			return nil, folderErr
		}
		client := ydbsdk.NewDatabaseClient(config.SDK)

		response, listErr := client.List(ctx, &ydb.ListDatabasesRequest{FolderId: folderID, PageSize: 100})
		if listErr == nil {
			matches := make([]*ydb.Database, 0, 1)
			for _, database := range response.Databases {
				if database.Name == d.Get("name").(string) {
					matches = append(matches, database)
				}
			}
			if len(matches) != 1 {
				listErr = fmt.Errorf("expected one database, found %d", len(matches))
			} else {
				databaseID = matches[0].Id
			}
		}
		err = listErr
		if err != nil {
			return nil, fmt.Errorf("failed to resolve data source Yandex Database by name: %v", err)
		}
	}

	req := ydb.GetDatabaseRequest{
		DatabaseId: databaseID,
	}

	client := ydbsdk.NewDatabaseClient(config.SDK)

	database, err := client.Get(ctx, &req)
	if err != nil {
		return nil, sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Yandex Database %q", d.Id()))
	}

	d.SetId(database.Id)
	d.Set("database_id", databaseID)

	return database, nil
}

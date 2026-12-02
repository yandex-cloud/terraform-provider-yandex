package pluginsdk

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	mdbsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/sdkcommon"
)

func DataSourceYandexMDBKafkaUser() *schema.Resource {
	dataSource := sdkcommon.ConvertResourceToDataSource(ResourceYandexMDBKafkaUser())
	sdkcommon.RemoveWriteOnlyFields(dataSource.Schema)
	dataSource.Schema["password"].AtLeastOneOf = nil

	dataSource.Description = "Get information about a user of the Yandex Managed Kafka cluster. For more information, see [the official documentation](https://yandex.cloud/docs/managed-kafka/concepts)."

	dataSource.Schema["cluster_id"].Computed = false
	dataSource.Schema["cluster_id"].Required = true
	dataSource.Schema["name"].Computed = false
	dataSource.Schema["name"].Required = true
	// TODO: SA1019: dataSource.Read is deprecated: Use ReadContext or ReadWithoutTimeout instead. This implementation does not support request cancellation initiated by Terraform, such as a system or practitioner sending SIGINT (Ctrl-c). This implementation also does not support warning diagnostics. (staticcheck)
	dataSource.Read = dataSourceYandexMDBKafkaUserRead
	return dataSource
}

func dataSourceYandexMDBKafkaUserRead(d *schema.ResourceData, meta interface{}) error {
	clusterID := d.Get("cluster_id").(string)
	userName := d.Get("name").(string)
	userID := mdbsdkcommon.ConstructResourceId(clusterID, userName)
	d.SetId(userID)
	return resourceYandexMDBKafkaUserRead(d, meta)
}

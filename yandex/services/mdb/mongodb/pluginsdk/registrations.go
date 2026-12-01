package pluginsdk

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	pluginsdkprovider "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/pluginsdk"
)

func init() {
	pluginsdkprovider.RegisterResourceAdapter(clusterResourceType, preserveChainingAllowed)
}

func Resources() map[string]*schema.Resource {
	return map[string]*schema.Resource{
		clusterResourceType: ResourceYandexMDBMongodbCluster(),
	}
}

func DataSources() map[string]*schema.Resource {
	return map[string]*schema.Resource{
		"yandex_mdb_mongodb_cluster": DataSourceYandexMDBMongodbCluster(),
	}
}

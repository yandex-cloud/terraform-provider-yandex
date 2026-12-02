package mdb_redis_cluster_v2

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	provider_config "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/redis/sdkcommon"
)

func GetClusterIdForDatasource(ctx context.Context, providerConfig *provider_config.Config, config tfsdk.Config) (string, diag.Diagnostics) {
	return service.GetClusterIdForDatasource(ctx, providerConfig, config)
}

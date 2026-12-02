package mdbcommon

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	mdbv1 "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/v1"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

func ClusterConnectionManagerSchema() *schema.Schema {
	return service.ClusterConnectionManagerSchema()
}

func ClusterConnectionManagerDataSourceSchema() *schema.Schema {
	return service.ClusterConnectionManagerDataSourceSchema()
}

func FlattenClusterConnectionManager(cm *mdbv1.ClusterConnectionManager) []interface{} {
	return service.FlattenClusterConnectionManager(cm)
}

func ExpandClusterConnectionManager(d *schema.ResourceData, connectionManagerPath string) *mdbv1.ClusterConnectionManager {
	return service.ExpandClusterConnectionManager(d, connectionManagerPath)
}

func ClusterConnectionManagerEnabledChangedPath(d *schema.ResourceData, connectionManagerPath, updateMaskPrefix string) []string {
	return service.ClusterConnectionManagerEnabledChangedPath(d, connectionManagerPath, updateMaskPrefix)
}

func ClusterConnectionManagerUpdateFields(connectionManagerPath, updateMaskPrefix string) map[string]string {
	return service.ClusterConnectionManagerUpdateFields(connectionManagerPath, updateMaskPrefix)
}

func CustomizeDiffClusterConnectionManager(unused0_0 context.Context, d *schema.ResourceDiff, connectionManagerPath string) error {
	return service.CustomizeDiffClusterConnectionManager(unused0_0, d, connectionManagerPath)
}

package mdbcommon

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	mdbv1 "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/v1"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

func UserConnectionManagerSchema() *schema.Schema {
	return service.UserConnectionManagerSchema()
}

func UserConnectionManagerDataSourceSchema() *schema.Schema {
	return service.UserConnectionManagerDataSourceSchema()
}

func FlattenUserConnectionManager(ucm *mdbv1.UserConnectionManager) []interface{} {
	return service.FlattenUserConnectionManager(ucm)
}

func ExpandUserConnectionManager(d *schema.ResourceData, userConnectionManagerPath string) *mdbv1.UserConnectionManager {
	return service.ExpandUserConnectionManager(d, userConnectionManagerPath)
}

func CustomizeDiffUserConnectionManager(unused0_0 context.Context, d *schema.ResourceDiff, userConnectionManagerPath string) error {
	return service.CustomizeDiffUserConnectionManager(unused0_0, d, userConnectionManagerPath)
}

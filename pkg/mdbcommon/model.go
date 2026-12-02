package mdbcommon

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

type BackupWindow = service.BackupWindow

var BackupWindowType = service.BackupWindowType

type MaintenanceWindow = service.MaintenanceWindow

var MaintenanceWindowType = service.MaintenanceWindowType

type Resource = service.Resource

var ResourceType = service.ResourceType

type Access = service.Access

func AccessAttrTypes(dataLens, webSql, serverless, dataTransfer, yandexQuery bool) map[string]attr.Type {
	return service.AccessAttrTypes(dataLens, webSql, serverless, dataTransfer, yandexQuery)
}

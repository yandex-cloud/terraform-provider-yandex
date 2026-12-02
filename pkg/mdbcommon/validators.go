package mdbcommon

import (
	"github.com/hashicorp/terraform-plugin-framework/path"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

type int64GreaterValidator = service.GreaterInt64Validator

func Int64GreaterValidator(expressions ...path.Expression) *int64GreaterValidator {
	return service.Int64GreaterValidator(expressions...)
}

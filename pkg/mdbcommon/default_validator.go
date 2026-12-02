package mdbcommon

import service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"

type stringToTimeValidator = service.StringToTimeValidator

func NewStringToTimeValidator() *stringToTimeValidator {
	return service.NewStringToTimeValidator()
}

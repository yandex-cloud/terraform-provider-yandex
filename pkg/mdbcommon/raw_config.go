package mdbcommon

import (
	"github.com/hashicorp/go-cty/cty"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

type RawConfigProvider = service.RawConfigProvider

func LookupRawConfigPath(d RawConfigProvider, path string) (cty.Value, bool) {
	return service.LookupRawConfigPath(d, path)
}

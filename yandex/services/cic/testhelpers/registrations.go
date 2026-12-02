package testhelpers

import (
	"reflect"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/cic/framework/yandex_cic_private_connection"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/cic/framework/yandex_cic_public_connection"
)

// ResourceRegistrationReplacements lists the CIC wrappers required in the provider registry.
func ResourceRegistrationReplacements() map[uintptr]func() resource.Resource {
	return map[uintptr]func() resource.Resource{
		reflect.ValueOf(yandex_cic_private_connection.NewResource).Pointer(): yandex_cic_private_connection.NewResourceWithMaskedLogging,
	}
}

// DataSourceRegistrationReplacements lists the CIC wrappers required in the provider registry.
func DataSourceRegistrationReplacements() map[uintptr]func() datasource.DataSource {
	return map[uintptr]func() datasource.DataSource{
		reflect.ValueOf(yandex_cic_private_connection.NewDataSource).Pointer(): yandex_cic_private_connection.NewDataSourceWithMaskedLogging,
		reflect.ValueOf(yandex_cic_public_connection.NewDataSource).Pointer():  yandex_cic_public_connection.NewDataSourceWithMaskedLogging,
	}
}

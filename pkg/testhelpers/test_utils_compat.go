package testhelpers

import (
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testhelpers"
)

// Deprecated: use yandex/services/iam/testhelpers.ImportIamBindingIdFunc.
func ImportIamBindingIdFunc(resourceName, role string) func(*terraform.State) (string, error) {
	return service.ImportIamBindingIdFunc(resourceName, role)
}

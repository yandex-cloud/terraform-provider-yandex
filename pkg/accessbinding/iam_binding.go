package accessbinding

import (
	"github.com/hashicorp/terraform-plugin-framework/resource"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/framework/accessbinding"
)

func NewIamBinding(updater ResourceIamUpdater) resource.Resource {
	return service.NewIamBinding(updater)
}

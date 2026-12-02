package accessbinding

import (
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/framework/accessbinding"
)

func CountBatches(size, batchSize int) int {
	return service.CountBatches(size, batchSize)
}

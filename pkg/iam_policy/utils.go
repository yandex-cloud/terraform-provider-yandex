package iam_policy

import (
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/framework/iam_policy"
	"google.golang.org/grpc/codes"
)

func IsStatusWithCode(err error, code codes.Code) bool {
	return service.IsStatusWithCode(err, code)
}

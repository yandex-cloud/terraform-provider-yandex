package iam_access

import (
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/framework/iam_access"
	"google.golang.org/grpc/codes"
)

func MergeBindings(bindings []*access.AccessBinding) []*access.AccessBinding {
	return service.MergeBindings(bindings)
}

func CanonicalMember(b *access.AccessBinding) string {
	return service.CanonicalMember(b)
}

func RoleToMembersList(role string, bindings []*access.AccessBinding) []string {
	return service.RoleToMembersList(role, bindings)
}

func RemoveRoleFromBindings(roleForRemove string, bindings []*access.AccessBinding) []*access.AccessBinding {
	return service.RemoveRoleFromBindings(roleForRemove, bindings)
}

func CountBatches(size, batchSize int) int {
	return service.CountBatches(size, batchSize)
}

func IsRequestIDPresent(err error) (string, bool) {
	return service.IsRequestIDPresent(err)
}

func IsStatusWithCode(err error, code codes.Code) bool {
	return service.IsStatusWithCode(err, code)
}

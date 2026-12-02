package iam_policy

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/framework/iam_policy"
)

type ResourceIamPolicyBindingUpdater = service.ResourceIamPolicyBindingUpdater

type Extractable = service.Extractable

type Settable = service.Settable

func GetResourceIamPolicyBindingFromState(ctx context.Context, state Extractable, diag *diag.Diagnostics) *access.AccessPolicyBinding {
	return service.GetResourceIamPolicyBindingFromState(ctx, state, diag)
}

func CalculatePolicyBindingChanges(current, desired []*access.AccessPolicyBinding) (
	toAdd []*access.AccessPolicyBinding,
	toRemove []string,
	toUpdate []*access.AccessPolicyBinding,
) {
	return service.CalculatePolicyBindingChanges(current, desired)
}

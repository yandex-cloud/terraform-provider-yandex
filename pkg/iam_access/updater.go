package iam_access

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/framework/iam_access"
)

type Policy = service.Policy

type PolicyDelta = service.PolicyDelta

type ResourceIamUpdater = service.ResourceIamUpdater

type Extractable = service.Extractable

type Settable = service.Settable

func GetResourceIamBindingsFromState(ctx context.Context, state Extractable, diag *diag.Diagnostics) []*access.AccessBinding {
	return service.GetResourceIamBindingsFromState(ctx, state, diag)
}

func GetResourceIamMemberFromState(ctx context.Context, state Extractable, diag *diag.Diagnostics) *access.AccessBinding {
	return service.GetResourceIamMemberFromState(ctx, state, diag)
}

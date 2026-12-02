package iam

import (
	"context"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testhelpers"
)

type ClientFactory = service.ClientFactory

type BindingsGetter = service.BindingsGetter

func TestAccCheckIamBindingEqualsMembers(ctx context.Context, clientForTest ClientFactory, idGetter idGetter, role string, expected []string) resource.TestCheckFunc {
	return service.TestAccCheckIamBindingEqualsMembers(ctx, clientForTest, idGetter, role, expected)
}

func TestAccCheckIamBindingContainsMembers(ctx context.Context, clientForTest ClientFactory, idGetter idGetter, role string, expected []string) resource.TestCheckFunc {
	return service.TestAccCheckIamBindingContainsMembers(ctx, clientForTest, idGetter, role, expected)
}

func TestAccCheckIamBindingEmpty(ctx context.Context, clientForTest ClientFactory, idGetter idGetter, role string) resource.TestCheckFunc {
	return service.TestAccCheckIamBindingEmpty(ctx, clientForTest, idGetter, role)
}

func IAMBindingImportTestStep(resourceName string, idGetter idGetter, role, identifierAttribute string) resource.TestStep {
	return service.IAMBindingImportTestStep(resourceName, idGetter, role, identifierAttribute)
}

type idGetter interface{ GetId() string }

package yandex_datasphere_community_iam_binding_test

import "testing"

import (
	dataspheresdk "github.com/yandex-cloud/go-sdk/v2/services/datasphere/v2"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	fixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/datasphere/testfixtures"
)

func communityClient(t *testing.T) fixtures.CommunityClient {
	return dataspheresdk.NewCommunityClient(test.ProviderConfig(t).SDKv2)
}

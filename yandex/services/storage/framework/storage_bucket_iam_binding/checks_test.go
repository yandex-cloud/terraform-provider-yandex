package storage_bucket_iam_binding_test

import "testing"

import (
	storagesdk "github.com/yandex-cloud/go-sdk/v2/services/storage/v1"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	fixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/testfixtures"
)

func bucketClient(t *testing.T) fixtures.BucketClient {
	return storagesdk.NewBucketClient(test.ProviderConfig(t).SDKv2)
}

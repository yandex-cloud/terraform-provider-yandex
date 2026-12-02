package s3

import (
	"context"

	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/framework/s3"
)

type ErrCode = service.ErrCode

const NoSuchBucket = service.NoSuchBucket

const AccessDenied = service.AccessDenied

const BadRequest = service.BadRequest

const Forbidden = service.Forbidden

const MalformedPolicy = service.MalformedPolicy

const BucketNotEmpty = service.BucketNotEmpty

const NoSuchBucketPolicy = service.NoSuchBucketPolicy

const NoSuchCORSConfiguration = service.NoSuchCORSConfiguration

const NotImplemented = service.NotImplemented

const NoSuchWebsiteConfiguration = service.NoSuchWebsiteConfiguration

const ObjectLockConfigurationNotFoundError = service.ObjectLockConfigurationNotFoundError

const NoSuchLifecycleConfiguration = service.NoSuchLifecycleConfiguration

const ServerSideEncryptionConfigurationNotFoundError = service.ServerSideEncryptionConfigurationNotFoundError

const NoSuchEncryptionConfiguration = service.NoSuchEncryptionConfiguration

func RetryOnCodes[T any](ctx context.Context, codes []ErrCode, f func() (T, error)) (T, error) {
	return service.RetryOnCodes[T](ctx, codes, f)
}

func RetryLongTermOperations[T any](ctx context.Context, f func() (T, error)) (T, error) {
	return service.RetryLongTermOperations[T](ctx, f)
}

func IsErr(err error, code ErrCode) bool {
	return service.IsErr(err, code)
}

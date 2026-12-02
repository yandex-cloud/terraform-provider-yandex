package s3

import (
	"context"

	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/framework/s3"
)

type Client = service.Client

func NewClient(ctx context.Context, accessKey, secretKey, iamToken, url string) (*Client, error) {
	return service.NewClient(ctx, accessKey, secretKey, iamToken, url)
}

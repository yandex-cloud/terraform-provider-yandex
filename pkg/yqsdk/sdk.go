package yqsdk

import (
	"context"

	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/yqsdk"
	"google.golang.org/grpc"
)

type SDK = service.SDK

func NewYQSDK(ctx context.Context, conf Config, opts ...grpc.DialOption) (*SDK, error) {
	return service.NewYQSDK(ctx, conf, opts...)
}

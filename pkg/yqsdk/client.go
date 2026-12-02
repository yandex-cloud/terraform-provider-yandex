package yqsdk

import (
	"context"

	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/yqsdk"
	"google.golang.org/grpc"
)

type YQClient = service.YQClient

type yqClient = service.Client

func NewYQClient(ctx context.Context, clientConn *grpc.ClientConn) *yqClient {
	return service.NewYQClient(ctx, clientConn)
}

package operation

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/anypb"

	operationpb "github.com/yandex-cloud/go-genproto/yandex/cloud/operation"
)

// Getter is implemented by both the public gRPC operation client and the SDK client.
type Getter interface {
	Get(context.Context, *operationpb.GetOperationRequest, ...grpc.CallOption) (*operationpb.Operation, error)
}

// NewRawOperation wraps a public API operation returned by a raw gRPC call.
// Wait and Metadata decode the actual protobuf types in the operation, without
// requiring a method-specific generated wrapper. For unregistered types the
// original Any is preserved so that callers can still wait for completion.
func NewRawOperation(client Getter, raw *operationpb.Operation) (*Operation, error) {
	if raw == nil {
		return nil, fmt.Errorf("operation is required")
	}
	if client == nil {
		return nil, fmt.Errorf("operation client is required")
	}
	return newOperation(raw, &Concretization{Poll: func(ctx context.Context, id string, opts ...grpc.CallOption) (YCOperation, error) {
		return client.Get(ctx, &operationpb.GetOperationRequest{OperationId: id}, opts...)
	}}, true)
}

func decodePayload(raw *anypb.Any, untyped bool) (proto.Message, error) {
	value, err := raw.UnmarshalNew()
	if untyped && errors.Is(err, protoregistry.NotFound) {
		return raw, nil
	}
	return value, err
}

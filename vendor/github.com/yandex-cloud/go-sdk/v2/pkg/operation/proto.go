package operation

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	polling "github.com/yandex-cloud/go-sdk/v2/pkg/operation/poll"
)

// Error extracts and returns the error from the provided YCOperation if it exists, otherwise returns nil.
func Error(op YCOperation) error {
	pb := op.GetError()
	if pb == nil {
		return nil
	}

	st := status.FromProto(pb)
	if st == nil {
		return nil
	}

	return st.Err()
}

// Response processes the response from a YCOperation and unmarshals it into a proto.Message.
func Response(op YCOperation) (proto.Message, error) {
	raw := op.GetResponse()
	if raw == nil {
		return nil, nil
	}

	return raw.UnmarshalNew()
}

// PollFunc defines a function type used to poll the status of an operation using its ID and return a YCOperation or an error.
type PollFunc func(ctx context.Context, operationId string, opts ...grpc.CallOption) (YCOperation, error)

// PollUntilDone repeatedly polls the status of a long-running operation until it is marked as done or the context is canceled.
// ctx is the context for managing the polling lifecycle and cancellation.
// operationId identifies the specific operation to be polled.
// poll is a function used to fetch the current state of the operation.
// pollInterval determines the duration to wait between polling attempts based on the attempt count.
// opts allows for additional gRPC call options to be passed during polling.
// Returns the completed YCOperation or an error if polling fails or the context is canceled.
func PollUntilDone(
	ctx context.Context,
	operationId string,
	poll PollFunc,
	pollInterval PollIntervalFunc,
	opts ...grpc.CallOption,
) (YCOperation, error) {
	return polling.UntilDone(ctx, operationId, poll, pollInterval, opts...)
}

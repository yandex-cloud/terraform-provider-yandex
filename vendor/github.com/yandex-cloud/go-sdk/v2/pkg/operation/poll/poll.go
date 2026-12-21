// Package poll waits for Cloud operations using the caller's own protobuf
// types. It does not import generated Cloud API descriptors.
package poll

import (
	"context"
	"fmt"
	"strconv"
	"time"

	rpcstatus "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const pollIntervalMetadataKey = "x-operation-poll-interval"

// Operation describes a Cloud operation without requiring a generated client.
type Operation interface {
	GetId() string
	GetDone() bool
	GetError() *rpcstatus.Status
}

// Wait returns the completed operation, including its original metadata and
// response. It skips polling for completed operations and reports service errors.
// The caller supplies a getter using the same protobuf types as the initial RPC.
func Wait[T Operation](
	ctx context.Context,
	op T,
	get func(context.Context, string, ...grpc.CallOption) (T, error),
	opts ...grpc.CallOption,
) (T, error) {
	if !op.GetDone() {
		if get == nil {
			var zero T
			return zero, fmt.Errorf("operation getter is required")
		}
		done, err := UntilDone(ctx, op.GetId(), get, func(int) time.Duration { return time.Second }, opts...)
		if err != nil {
			return done, err
		}
		op = done
	}
	if failure := op.GetError(); failure != nil {
		if err := status.FromProto(failure).Err(); err != nil {
			return op, fmt.Errorf("operation (id=%s) failed: %w", op.GetId(), err)
		}
	}
	return op, nil
}

// UntilDone polls by ID and returns the final operation without interpreting
// its result. Server retry hints take precedence over the supplied interval.
func UntilDone[T interface{ GetDone() bool }](
	ctx context.Context,
	operationID string,
	get func(context.Context, string, ...grpc.CallOption) (T, error),
	pollInterval func(int) time.Duration,
	opts ...grpc.CallOption,
) (T, error) {
	var zero T
	var headers metadata.MD
	opts = append(opts, grpc.Header(&headers))

	// Replicas may not have received a newly created operation yet.
	const maxNotFoundRetry = 3

	notFoundCount := 0
	attempt := 0

	for {
		if err := ctx.Err(); err != nil {
			return zero, fmt.Errorf("operation (id=%s) wait context done: %w", operationID, err)
		}
		headers = metadata.MD{}

		polledOperation, err := get(ctx, operationID, opts...)
		if err != nil {
			st, ok := status.FromError(err)
			if notFoundCount < maxNotFoundRetry && ok && st.Code() == codes.NotFound {
				notFoundCount++
			} else {
				// Message needed to distinguish poll fail and operation error, which are both gRPC status.
				return zero, fmt.Errorf("operation (id=%s) poll fail: %w", operationID, err)
			}
		} else if polledOperation.GetDone() {
			return polledOperation, nil
		}

		interval := pollInterval(attempt)
		attempt++

		if values := headers.Get(pollIntervalMetadataKey); len(values) > 0 {
			i, err := strconv.Atoi(values[0])
			if err == nil {
				interval = time.Duration(i) * time.Second
			}
		}

		if interval <= 0 {
			continue
		}

		waitTimer := time.NewTimer(interval)
		select {
		case <-waitTimer.C:
		case <-ctx.Done():
			waitTimer.Stop()
			return zero, fmt.Errorf("operation (id=%s) wait context done: %w", operationID, ctx.Err())
		}
	}
}

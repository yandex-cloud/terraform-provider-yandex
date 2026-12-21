package requestid

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// LegacyClientRequestIDInterceptor reproduces cloud-go/sdk/pkg/requestid for
// migrating callers. Server IDs come only from response headers. Errors keep
// the original log field names, order and gRPC status without unwrapping.
func LegacyClientRequestIDInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		ids := RequestIDs{ClientTraceID: outgoingID(md, clientTraceIDHeader), ClientRequestID: uuid.NewString()}
		ctx = withMetadata(ctx, map[string]string{
			clientRequestIDHeader: ids.ClientRequestID,
			clientTraceIDHeader:   ids.ClientTraceID,
		})

		var header metadata.MD
		opts = append(opts, grpc.Header(&header))
		err := invoke(ctx, method, req, reply, cc, opts...)
		if err == nil {
			return nil
		}
		// In nested chains the innermost interceptor sent the actual request ID.
		if _, ok := err.(*legacyRequestError); ok {
			return err
		}

		ids.RequestID = getKeyFromMD(header, requestIDHeader)
		ids.ServerTraceID = getKeyFromMD(header, serverTraceIDHeader)
		return &legacyRequestError{cause: err, ids: ids}
	}
}

type legacyRequestError struct {
	cause error
	ids   RequestIDs
}

func (e *legacyRequestError) Error() string {
	return legacyField("server-request-id", e.ids.RequestID) +
		legacyField("server-trace-id", e.ids.ServerTraceID) +
		legacyField("client-request-id", e.ids.ClientRequestID) +
		legacyField("client-trace-id", e.ids.ClientTraceID) +
		e.cause.Error()
}

func legacyField(name, value string) string {
	if value == "" {
		return ""
	}
	return name + " = " + value + " "
}

func (e *legacyRequestError) GRPCStatus() *status.Status {
	return status.Convert(e.cause)
}

package requestid

import (
	"cmp"
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	clientRequestIDHeader = "x-client-request-id"
	requestIDHeader       = "x-request-id"
	clientTraceIDHeader   = "x-client-trace-id"
	serverTraceIDHeader   = "x-server-trace-id"
)

// Interceptor is a gRPC unary client interceptor for propagating trace and request IDs across service boundaries.
// It injects client-side headers and captures server-side headers to track the request lifecycle.
// The interceptor appends metadata and wraps errors with correlated request and trace information.
func Interceptor() grpc.UnaryClientInterceptor {
	return interceptor(requestIDHeader)
}

// ClientRequestIDInterceptor sends a fresh x-client-request-id with each RPC.
// It preserves the outgoing trace ID and leaves x-request-id to the server.
// On error, RequestIDsFromError exposes both IDs separately.
func ClientRequestIDInterceptor() grpc.UnaryClientInterceptor {
	return interceptor(clientRequestIDHeader)
}

func interceptor(idHeader string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req interface{}, reply interface{}, conn *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		ids := RequestIDs{ClientTraceID: outgoingID(md, clientTraceIDHeader)}
		headers := map[string]string{clientTraceIDHeader: ids.ClientTraceID}
		if idHeader == clientRequestIDHeader {
			ids.ClientRequestID = uuid.NewString()
			headers[clientRequestIDHeader] = ids.ClientRequestID
		} else {
			ids.RequestID = outgoingID(md, requestIDHeader)
			headers[requestIDHeader] = ids.RequestID
		}

		ctx = withMetadata(ctx, headers)
		var responseHeader, responseTrailer metadata.MD
		opts = append(opts, grpc.Header(&responseHeader), grpc.Trailer(&responseTrailer))
		err := invoker(ctx, method, req, reply, conn, opts...)
		return wrapError(err, ids, responseHeader, responseTrailer)
	}
}

func outgoingID(md metadata.MD, key string) string {
	if values := md.Get(key); len(values) > 0 {
		return values[0]
	}
	return uuid.NewString()
}

// RequestIDs represents a collection of identifiers for tracking client and server request and trace information.
// ClientTraceID is a unique identifier for tracing client requests.
// RequestID is a unique identifier for server requests, typically derived from server response headers.
// ServerTraceID is a unique trace identifier for server-side operations, typically derived from server response headers.
// ClientRequestID is the ID sent by ClientRequestIDInterceptor for this RPC.
type RequestIDs struct {
	ClientTraceID   string
	RequestID       string
	ServerTraceID   string
	ClientRequestID string
}

// ErrorWithRequestIDs wraps an original error and associates it with client and server request/trace IDs.
type ErrorWithRequestIDs struct {
	OrigErr error
	IDs     RequestIDs
}

// Error returns a formatted error message including server and client request/trace IDs, followed by the original error message.
func (e *ErrorWithRequestIDs) Error() (msg string) {
	if e.IDs.RequestID != "" {
		msg += fmt.Sprintf("%s = %s ", requestIDHeader, e.IDs.RequestID)
	}

	if e.IDs.ServerTraceID != "" {
		msg += fmt.Sprintf("%s = %s ", serverTraceIDHeader, e.IDs.ServerTraceID)
	}

	if e.IDs.ClientRequestID != "" {
		msg += fmt.Sprintf("%s = %s ", clientRequestIDHeader, e.IDs.ClientRequestID)
	}

	if e.IDs.ClientTraceID != "" {
		msg += fmt.Sprintf("%s = %s ", clientTraceIDHeader, e.IDs.ClientTraceID)
	}

	return msg + e.OrigErr.Error()
}

// GRPCStatus converts the original error into a gRPC status representation and returns the associated status.
func (e ErrorWithRequestIDs) GRPCStatus() *status.Status {
	return status.Convert(e.OrigErr)
}

// Unwrap returns the original error for use with errors.Is and errors.As.
func (e *ErrorWithRequestIDs) Unwrap() error {
	return e.OrigErr
}

// RequestIDsFromError extracts RequestIDs from an error if it contains request-related context. Returns ok as true if successful.
// Returns a copy of RequestIDs to prevent mutation of the error's internal state.
func RequestIDsFromError(err error) (*RequestIDs, bool) {
	if legacy, ok := err.(*legacyRequestError); ok {
		ids := legacy.ids
		return &ids, true
	}
	if withID, ok := err.(*ErrorWithRequestIDs); ok {
		ids := withID.IDs
		return &ids, true
	}

	return nil, false
}

// ContextWithClientTraceID returns a new context embedding the provided clientTraceID for outgoing requests.
func ContextWithClientTraceID(ctx context.Context, clientTraceID string) context.Context {
	return withMetadata(ctx, map[string]string{
		clientTraceIDHeader: clientTraceID,
	})
}

// wrapError wraps an error with client and server request/trace IDs, enriching error context with additional metadata.
// If the error is already wrapped with request IDs, it returns the original error. Returns nil if the input error is nil.
func wrapError(err error, ids RequestIDs, responseHeader, responseTrailer metadata.MD) error {
	if err == nil {
		return nil
	}

	if _, ok := err.(*ErrorWithRequestIDs); ok {
		return err
	}

	ids.RequestID = cmp.Or(getKeyFromMD(responseHeader, requestIDHeader), getKeyFromMD(responseTrailer, requestIDHeader), ids.RequestID)
	ids.ServerTraceID = cmp.Or(getKeyFromMD(responseHeader, serverTraceIDHeader), getKeyFromMD(responseTrailer, serverTraceIDHeader))
	return &ErrorWithRequestIDs{OrigErr: err, IDs: ids}
}

// getKeyFromMD retrieves the first value associated with the given key from the metadata.MD headers.
// Returns an empty string if the key is not present.
func getKeyFromMD(md metadata.MD, key string) string {
	keyValues := md.Get(key)
	if len(keyValues) == 0 {
		return ""
	}

	return keyValues[0]
}

// withMetadata adds the specified metadata to the outgoing gRPC context and returns the updated context.
func withMetadata(ctx context.Context, meta map[string]string) context.Context {
	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		md = metadata.MD{}
	} else {
		md = md.Copy()
	}

	for k, v := range meta {
		md.Set(k, v)
	}

	return metadata.NewOutgoingContext(ctx, md)
}

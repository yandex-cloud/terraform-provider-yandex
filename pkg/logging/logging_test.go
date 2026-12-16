package logging

import (
	"bytes"
	"context"
	"log"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestAPILoggingWithSensitivePayloads(t *testing.T) {
	var output bytes.Buffer
	writer := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(writer) })

	request := wrapperspb.String("request fixture")
	response := wrapperspb.String("response fixture")
	st, err := status.New(codes.InvalidArgument, "error message fixture").WithDetails(wrapperspb.String("status detail fixture"))
	require.NoError(t, err)
	apiError := st.Err()

	invoke := func(_ context.Context, _ string, req, resp interface{}, _ *grpc.ClientConn, opts ...grpc.CallOption) error {
		require.Same(t, request, req)
		require.Same(t, response, resp)
		for _, opt := range opts {
			if trailer, ok := opt.(grpc.TrailerCallOption); ok {
				*trailer.TrailerAddr = metadata.Pairs(
					"x-server-trace-id", "test-server-trace-id",
					"grpc-status-details-bin", "binary status fixture",
				)
			}
		}
		return apiError
	}
	intercept := NewAPILoggingUnaryInterceptor()
	method := "/example.Service/Run"
	ctx := metadata.AppendToOutgoingContext(WithSensitiveAPIPayloads(context.Background()), "x-request-id", "test-request-id")

	require.ErrorIs(t, intercept(ctx, method, request, response, nil, invoke), apiError)
	logged := output.String()
	require.Contains(t, logged, "test-request-id")
	require.Contains(t, logged, "test-server-trace-id")
	require.Contains(t, logged, "INVALID_ARGUMENT")
	require.NotContains(t, logged, "request fixture")
	require.NotContains(t, logged, "response fixture")
	require.NotContains(t, logged, "error message fixture")
	require.NotContains(t, logged, "status detail fixture")
	require.NotContains(t, logged, "grpc-status-details-bin")
	require.NotContains(t, logged, "binary status fixture")

	output.Reset()
	require.ErrorIs(t, intercept(context.Background(), method, request, response, nil, invoke), apiError)
	logged = output.String()
	require.Contains(t, logged, "request fixture")
	require.Contains(t, logged, "response fixture")
	require.Contains(t, logged, "error message fixture")
	require.Contains(t, logged, "status detail fixture")
	require.Contains(t, logged, "binary status fixture")
}

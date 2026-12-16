package kubernetes_marketplace_helm_release

import (
	"context"
	"strings"
	"testing"
	"time"

	operationpb "github.com/yandex-cloud/go-genproto/yandex/cloud/operation"
	sdkop "github.com/yandex-cloud/go-sdk/v2/pkg/operation"
	"github.com/yandex-cloud/go-sdk/v2/pkg/transport/middleware/requestid"
	statuspb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestWaitOperationWithoutResponseIgnoresResponseType(t *testing.T) {
	response, err := anypb.New(&emptypb.Empty{})
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	poll := func(context.Context, string, ...grpc.CallOption) (sdkop.YCOperation, error) {
		return &operationpb.Operation{
			Id:     "operation-id",
			Done:   true,
			Result: &operationpb.Operation_Response{Response: response},
		}, nil
	}

	err = waitOperationWithoutResponse(context.Background(), "operation-id", poll, func(int) time.Duration { return 0 })
	if err != nil {
		t.Fatalf("wait operation: %v", err)
	}
}

func TestWaitOperationWithoutResponseReturnsOperationError(t *testing.T) {
	poll := func(context.Context, string, ...grpc.CallOption) (sdkop.YCOperation, error) {
		return &operationpb.Operation{
			Id:   "operation-id",
			Done: true,
			Result: &operationpb.Operation_Error{Error: &statuspb.Status{
				Code:    int32(codes.Internal),
				Message: "install failed",
			}},
		}, nil
	}

	err := waitOperationWithoutResponse(context.Background(), "operation-id", poll, func(int) time.Duration { return 0 })
	if err == nil || !strings.Contains(err.Error(), "install failed") {
		t.Fatalf("expected operation error, got %v", err)
	}
	const want = "Marketplace API status is Internal. Operation ID is operation-id."
	diagnostic := helmReleaseAPIDiagnostic("Failed to install Helm release", err, "operation-id")
	if got := diagnostic.Detail(); got != want {
		t.Errorf("expected diagnostic detail %q, got %q", want, got)
	}
}

func TestHelmReleaseAPIDiagnosticOmitsErrorDetail(t *testing.T) {
	err := &requestid.ErrorWithRequestIDs{
		OrigErr: status.Error(codes.InvalidArgument, "error message fixture"),
		IDs:     requestid.RequestIDs{RequestID: "test-request-id"},
	}
	diagnostic := helmReleaseAPIDiagnostic("Failed to update Helm release", err, "")
	if got, want := diagnostic.Detail(), "Marketplace API status is InvalidArgument. Request ID is test-request-id."; got != want {
		t.Errorf("expected diagnostic detail %q, got %q", want, got)
	}
}

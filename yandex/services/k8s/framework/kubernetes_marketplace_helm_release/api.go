package kubernetes_marketplace_helm_release

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	marketplace "github.com/yandex-cloud/go-genproto/yandex/cloud/k8s/marketplace/v1"
	operation "github.com/yandex-cloud/go-genproto/yandex/cloud/operation"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	sdkop "github.com/yandex-cloud/go-sdk/v2/pkg/operation"
	"github.com/yandex-cloud/go-sdk/v2/pkg/transport/middleware/requestid"
	marketplacesdk "github.com/yandex-cloud/go-sdk/v2/services/k8s/marketplace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/yandex-cloud/terraform-provider-yandex/pkg/logging"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/retry"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/validate"
)

func installHelmRelease(ctx context.Context, sdk *ycsdk.SDK, req *marketplace.InstallHelmReleaseRequest) (string, diag.Diagnostics) {
	var diags diag.Diagnostics

	ctx = logging.WithSensitiveAPIPayloads(ctx)
	op, err := marketplacesdk.NewHelmReleaseClient(sdk).Install(ctx, req)
	if err != nil {
		diags.Append(helmReleaseAPIDiagnostic("Failed to install Helm Release", err, ""))
	}

	if op == nil {
		return "", diags
	}

	operationID := op.ID()
	tflog.Debug(ctx, "Waiting for Helm Release installation", map[string]any{"operation_id": operationID})
	err = waitHelmReleaseOperation(ctx, sdk, operationID)
	if err != nil {
		diags.Append(helmReleaseAPIDiagnostic("Failed to wait for Helm Release installation", err, operationID))
	}

	return op.Metadata().GetHelmReleaseId(), diags
}

func waitHelmReleaseOperation(ctx context.Context, sdk *ycsdk.SDK, operationID string) error {
	conn, err := sdk.GetConnection(ctx, marketplacesdk.HelmReleaseOperationPoller)
	if err != nil {
		return err
	}

	client := operation.NewOperationServiceClient(conn)
	poll := func(ctx context.Context, operationID string, opts ...grpc.CallOption) (sdkop.YCOperation, error) {
		return client.Get(ctx, &operation.GetOperationRequest{OperationId: operationID}, opts...)
	}

	return waitOperationWithoutResponse(ctx, operationID, poll, func(int) time.Duration { return 5 * time.Second })
}

func waitOperationWithoutResponse(
	ctx context.Context,
	operationID string,
	poll sdkop.PollFunc,
	pollInterval sdkop.PollIntervalFunc,
) error {
	op, err := sdkop.PollUntilDone(ctx, operationID, poll, pollInterval)
	if err != nil {
		return err
	}
	if err := sdkop.Error(op); err != nil {
		return fmt.Errorf("operation (id=%s) failed: %w", operationID, err)
	}
	return nil
}

func getHelmRelease(ctx context.Context, sdk *ycsdk.SDK, id string) (*marketplace.HelmRelease, diag.Diagnostic) {
	ctx = logging.WithSensitiveAPIPayloads(ctx)
	helmRelease, err := marketplacesdk.NewHelmReleaseClient(sdk).Get(ctx, &marketplace.GetHelmReleaseRequest{
		Id: id,
	})
	if err != nil {
		if validate.IsStatusWithCode(err, codes.NotFound) {
			return nil, nil
		}

		return nil, helmReleaseAPIDiagnostic("Failed to read Helm Release", err, "")
	}
	return helmRelease, nil
}

func updateHelmRelease(ctx context.Context, sdk *ycsdk.SDK, req *marketplace.UpdateHelmReleaseRequest) diag.Diagnostic {
	if req == nil {
		return nil
	}

	ctx = logging.WithSensitiveAPIPayloads(ctx)
	op, err := retry.ConflictingOperationV2(ctx, sdk, func() (*marketplacesdk.HelmReleaseUpdateOperation, error) {
		return marketplacesdk.NewHelmReleaseClient(sdk).Update(ctx, req)
	})
	var operationID string
	if err == nil {
		operationID = op.ID()
		tflog.Debug(ctx, "Waiting for Helm Release update", map[string]any{"operation_id": operationID})
		_, err = op.Wait(ctx)
	}
	if err != nil {
		return helmReleaseAPIDiagnostic("Failed to update Helm release", err, operationID)
	}
	return nil
}

func uninstallHelmRelease(ctx context.Context, sdk *ycsdk.SDK, req *marketplace.UninstallHelmReleaseRequest) diag.Diagnostic {
	if req == nil {
		return nil
	}

	ctx = logging.WithSensitiveAPIPayloads(ctx)
	op, err := retry.ConflictingOperationV2(ctx, sdk, func() (*marketplacesdk.HelmReleaseUninstallOperation, error) {
		return marketplacesdk.NewHelmReleaseClient(sdk).Uninstall(ctx, req)
	})
	var operationID string
	if err == nil {
		operationID = op.ID()
		tflog.Debug(ctx, "Waiting for Helm Release uninstall", map[string]any{"operation_id": operationID})
		_, err = op.Wait(ctx)
	}
	if err != nil {
		return helmReleaseAPIDiagnostic("Failed to delete Helm release", err, operationID)
	}
	return nil
}

func helmReleaseAPIDiagnostic(summary string, err error, operationID string) diag.Diagnostic {
	code := status.Code(err)
	if code == codes.Unknown {
		code = status.FromContextError(err).Code()
	}
	detail := fmt.Sprintf("Marketplace API status is %s.", code)
	if operationID != "" {
		detail += fmt.Sprintf(" Operation ID is %s.", operationID)
	}
	var requestError *requestid.ErrorWithRequestIDs
	if errors.As(err, &requestError) && requestError.IDs.RequestID != "" {
		detail += fmt.Sprintf(" Request ID is %s.", requestError.IDs.RequestID)
	}
	return diag.NewErrorDiagnostic(summary, detail)
}

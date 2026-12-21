package sdk

import (
	"github.com/yandex-cloud/go-sdk/v2/pkg/operation"
	operationsdk "github.com/yandex-cloud/go-sdk/v2/services/operation"
	operationpb "github.com/yandex-cloud/go-genproto/yandex/cloud/operation"
)

// WrapOperation accepts the result pair of a public gRPC call and polls it using this SDK.
// Prefer the typed operation returned by generated SDK clients when available.
func (sdk *SDK) WrapOperation(raw *operationpb.Operation, err error) (*operation.Operation, error) {
	if err != nil {
		return nil, err
	}
	return operation.NewRawOperation(operationsdk.NewOperationClient(sdk), raw)
}

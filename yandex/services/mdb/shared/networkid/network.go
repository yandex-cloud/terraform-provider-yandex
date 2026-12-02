package networkid

import (
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
)

func NetworkId(networkID basetypes.StringValue, config *config.State) (string, diag.Diagnostic) {
	if config.Endpoint.ValueString() == common.DefaultEndpoint && len(networkID.ValueString()) == 0 {
		return "", diag.NewErrorDiagnostic(
			"Failed to validate network_id field",
			"Error while validating network_id field: empty network_id field",
		)
	}
	return networkID.ValueString(), nil
}

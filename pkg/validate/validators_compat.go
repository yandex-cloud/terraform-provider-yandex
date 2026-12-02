package validate

import (
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared/networkid"
)

// Deprecated: use yandex/services/mdb/shared.NetworkId.
func NetworkId(networkID basetypes.StringValue, config *config.State) (string, diag.Diagnostic) {
	return service.NetworkId(networkID, config)
}

package defaultschema

import (
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/framework/defaultschema"
)

// Deprecated: use yandex/services/iam/framework/defaultschema.ServiceAccountId.
func ServiceAccountId() *schema.StringAttribute { return service.ServiceAccountId() }

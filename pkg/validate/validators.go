package validate

import (
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
)

func FolderID(folderID basetypes.StringValue, config *config.State) (string, diag.Diagnostic) {
	if folderID.ValueString() != "" {
		return folderID.ValueString(), nil
	}

	if config.FolderID.ValueString() != "" {
		return config.FolderID.ValueString(), nil
	}

	return "", diag.NewErrorDiagnostic(
		"Failed to determine folder_id",
		"Error while determine folder_id: please set 'folder_id' key in this resource or at provider level",
	)
}

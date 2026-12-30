package acceptance

import (
	"context"
	"os"

	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/envlookup"
	replayConfig "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex"
)

func ordinaryMode() bool {
	mode := os.Getenv("TF_ACCEPTANCE_REPLAY_MODE")
	return (mode == "" || mode == "off") && replayConfig.AcceptanceSDK == nil
}

// CheckCloudFolder checks that the folder selected by the ordinary acceptance
// environment belongs to its explicitly configured cloud. The provider
// argument is kept for compatibility with existing callers.
func CheckCloudFolder(ctx context.Context, _ *yandex.Config) error {
	if os.Getenv("TF_ACC") == "" || !ordinaryMode() {
		return nil
	}

	cloud, folder := os.Getenv("YC_CLOUD_ID"), os.Getenv("YC_FOLDER_ID")
	if cloud == "" || folder == "" {
		return nil
	}

	_, err := envlookup.EnvironmentTransport().FolderByID(ctx, nil, cloud, folder)
	return err
}

package acceptanceenv

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/envlookup"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

var testCloudID = "not initialized"
var testOrganizationID = "not initialized"
var testCloudName = "not initialized"
var testFolderID = "not initialized"
var testFolderName = "not initialized"
var testRoleID = "resource-manager.clouds.member"
var testUserLogin1 = "no user login"
var testUserLogin2 = "no user login"
var testUserID1 = "no user id"
var testUserID2 = "no user id"

var initialized struct {
	sync.Mutex
	done bool
}

func Load() {
	if os.Getenv("TF_ACC") == "" {
		return
	}
	initialized.Lock()
	defer initialized.Unlock()
	if initialized.done {
		return
	}
	if err := setTestIDs(); err != nil {
		panic(fmt.Errorf("initialize acceptance environment: %w", err))
	}
	initialized.done = true
}

func FolderName() string {
	Load()
	return testFolderName
}

func CloudName() string {
	Load()
	return testCloudName
}

func RoleID() string {
	Load()
	return testRoleID
}

func CloudID() string {
	Load()
	return testCloudID
}

func OrganizationID() string {
	Load()
	return testOrganizationID
}

func FolderID() string {
	Load()
	return testFolderID
}

func UserID1() string {
	Load()
	return testUserID1
}

func UserID2() string {
	Load()
	return testUserID2
}

func UserLogin1() string {
	Load()
	return testUserLogin1
}

func UserLogin2() string {
	Load()
	return testUserLogin2
}

func setTestIDs() error {
	// init sdk client based on env var
	transport := envlookup.EnvironmentTransport()

	providerConfig := &providerconfig.Config{
		Endpoint:                       transport.Endpoint,
		Plaintext:                      transport.Plaintext,
		Insecure:                       transport.Insecure,
		Token:                          os.Getenv("YC_TOKEN"),
		ServiceAccountKeyFileOrContent: os.Getenv("YC_SERVICE_ACCOUNT_KEY_FILE"),
	}
	ctx := context.Background()
	if err := providerConfig.InitAndValidate(ctx, "acceptance-tests", false); err != nil {
		return err
	}

	if providerConfig.SDK != nil && providerConfig.SDK != config.AcceptanceSDK {
		defer providerConfig.SDK.Shutdown(ctx)
	}

	// setup example ID values for test cases
	testCloudID = os.Getenv("YC_CLOUD_ID")
	testOrganizationID = os.Getenv("YC_ORGANIZATION_ID")

	testFolderID = os.Getenv("YC_FOLDER_ID")
	folder, err := transport.FolderByID(ctx, providerConfig.SDK, testCloudID, testFolderID)
	if err != nil {
		return err
	}
	if folder != nil {
		testFolderName = folder.Name
		if testCloudID == "" {
			testCloudID = folder.CloudId
		}
	} else {
		testFolderName = "no folder name detected"
	}
	testCloudName = envlookup.CloudNameByID(providerConfig.SDK, testCloudID)

	testUserLogin1 = os.Getenv("YC_LOGIN")
	testUserLogin2 = os.Getenv("YC_LOGIN_2")

	testUserID1 = envlookup.UserIDByLogin(providerConfig.SDK, testUserLogin1)
	testUserID2 = envlookup.UserIDByLogin(providerConfig.SDK, testUserLogin2)

	return nil
}

package testhelpers

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/envlookup"
	yandex_framework "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/providermux"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex"
)

var AccProviders map[string]tfprotov6.ProviderServer

// AccProvider is retained for existing external acceptance overlays.
var AccProvider = yandex_framework.NewFrameworkProvider()

// AccProviderFactories is the compatibility path for older external overlays.
// Public tests should use acceptance.ProtoV6ProviderFactories(t) to isolate their providers.
var AccProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"yandex": sync.OnceValues(func() (tfprotov6.ProviderServer, error) {
		factory, err := NewFrameworkProviderServer(context.Background())
		if err != nil {
			return nil, fmt.Errorf("initialize acceptance provider: %w", err)
		}
		return factory(), nil
	}),
}

var AccEnvVars = []string{
	"YC_FOLDER_ID",
	"YC_ZONE",
	"YC_LOGIN",
	"YC_LOGIN_2",
	"YC_STORAGE_ENDPOINT_URL",
	"YC_MESSAGE_QUEUE_ENDPOINT",
}

var AccForAuthEnvVars = []string{
	"YC_TOKEN",
	"YC_SERVICE_ACCOUNT_KEY_FILE",
}

var cloudID = "not initialized"
var organizationID = "not initialized"
var cloudName = "not initialized"
var folderID = "not initialized"
var folderName = "not initialized"
var roleID = "resource-manager.clouds.member"
var userLogin1 = "no user login"
var userLogin2 = "no user login"
var userID1 = "no user id"
var userID2 = "no user id"
var storageEndpoint = "no.storage.endpoint"

func NewFrameworkProviderServer(ctx context.Context) (func() tfprotov6.ProviderServer, error) {
	pluginProvider, err := yandex.NewPluginSDKProvider()
	if err != nil {
		return nil, err
	}
	return providermux.New(ctx, pluginProvider, AccProvider)
}

// The private overlay registers the shared acceptance replay adapter.
var acceptanceReplayTest func(*testing.T, []string, func(func(int) string) resource.TestCase)

func acceptanceTransferRequested() bool {
	return vcrTest != nil &&
		(os.Getenv("TF_REPLAY_MODE") != "" || os.Getenv("TF_REPLAY_SA") != "")
}

// RunAcceptanceReplay preserves the existing package TestMain. Each opted-in
// test attaches to its own session.
func RunAcceptanceReplay(m *testing.M, _ string, _ ...string) {
	if acceptanceTransferRequested() {
		fmt.Fprintln(os.Stderr, "Acceptance tests cannot run with a storage transfer")
		os.Exit(1)
	}
	m.Run()
}

// RunReplayableAcceptance runs one test case with random or recorded inputs.
func RunReplayableAcceptance(t *testing.T, methods []string, testCase func(func(int) string) resource.TestCase) {
	t.Helper()
	if acceptanceReplayEnabled(t) {
		acceptanceReplayTest(t, methods, testCase)
		return
	}
	resource.Test(t, testCase(acctest.RandString))
}

var acceptanceEnabled = os.Getenv("TF_ACC") != ""
var testIDs struct {
	sync.Mutex
	loaded bool
}

func loadTestIDs() {
	if !acceptanceEnabled || AcceptanceReplayMode() != "" || acceptanceTransferRequested() {
		return
	}
	testIDs.Lock()
	defer testIDs.Unlock()
	if testIDs.loaded {
		return
	}
	if err := setTestIDs(); err != nil {
		panic(err)
	}
	testIDs.loaded = true
}

// AcceptanceReplayMode returns the explicit opt-in mode for acceptance tests.
func AcceptanceReplayMode() string {
	mode := os.Getenv("TF_ACCEPTANCE_REPLAY_MODE")
	if mode == "off" {
		return ""
	}
	return mode
}

func init() {
	mode := AcceptanceReplayMode()
	if mode != "" && mode != "record" && mode != "replay" {
		panic("Acceptance requires record or replay mode")
	}
}

func AccPreCheck(t *testing.T) {
	t.Helper()
	if AcceptanceReplayMode() != "" {
		if config.AcceptanceSDK == nil {
			t.Fatal("Acceptance Record/Replay requires the configured test SDK")
		}
		// The shared replay runner validates the folder and mode credentials.
		return
	}
	for _, varName := range AccEnvVars {
		if val := os.Getenv(varName); val == "" {
			t.Fatalf("%s must be set for acceptance tests", varName)
		}
	}

	for _, varName := range AccForAuthEnvVars {
		if val := os.Getenv(varName); val != "" {
			if err := acceptance.CheckCloudFolder(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("one of the variables: %s must be set for acceptance tests", strings.Join(AccForAuthEnvVars, ", "))
}

func GetExampleFolderName() string {
	loadTestIDs()
	return folderName
}

func GetExampleCloudName() string {
	loadTestIDs()
	return cloudName
}

func GetExampleRoleID() string {
	return roleID
}

func GetExampleCloudID() string {
	loadTestIDs()
	return cloudID
}

func GetExampleOrganizationID() string {
	loadTestIDs()
	return organizationID
}

func GetExampleFolderID() string {
	if AcceptanceReplayMode() != "" || acceptanceTransferRequested() {
		return os.Getenv("YC_FOLDER_ID")
	}
	loadTestIDs()
	return folderID
}

func GetExampleUserID1() string {
	loadTestIDs()
	return userID1
}

func GetExampleUserID2() string {
	loadTestIDs()
	return userID2
}

func GetExampleUserLogin1() string {
	loadTestIDs()
	return userLogin1
}

func GetExampleUserLogin2() string {
	loadTestIDs()
	return userLogin2
}

func GetExampleStorageEndpoint() string {
	loadTestIDs()
	return storageEndpoint
}

func GetBillingAccountId() string {
	return os.Getenv("YC_BILLING_TEST_ACCOUNT_ID_1")
}

func setTestIDs() error {
	ctx := context.Background()
	transport := envlookup.EnvironmentTransport()
	sdk, err := transport.NewEnvironmentSDK(ctx)
	if err != nil {
		return err
	}

	defer sdk.Shutdown(ctx)

	// setup example ID values for test cases
	cloudID = os.Getenv("YC_CLOUD_ID")
	organizationID = os.Getenv("YC_ORGANIZATION_ID")

	folderID = os.Getenv("YC_FOLDER_ID")
	folder, err := transport.FolderByID(ctx, sdk, cloudID, folderID)
	if err != nil {
		return err
	}
	if folder != nil {
		folderName = folder.Name
		if cloudID == "" {
			cloudID = folder.CloudId
		}
	} else {
		folderName = "no folder name detected"
	}
	cloudName = envlookup.CloudNameByID(sdk, cloudID)

	userLogin1 = os.Getenv("YC_LOGIN")
	userLogin2 = os.Getenv("YC_LOGIN_2")

	userID1 = envlookup.UserIDByLogin(sdk, userLogin1)
	userID2 = envlookup.UserIDByLogin(sdk, userLogin2)

	storageEndpoint = os.Getenv("YC_STORAGE_ENDPOINT_URL")

	return nil
}

func saveAndUnsetEnvVars(varNames []string) map[string]string {
	storage := make(map[string]string, len(varNames))

	for _, v := range varNames {
		storage[v] = os.Getenv(v)
		os.Unsetenv(v)
	}

	return storage
}

func restoreEnvVars(storage map[string]string) error {
	for varName, varValue := range storage {
		if err := os.Setenv(varName, varValue); err != nil {
			return err
		}
	}
	return nil
}

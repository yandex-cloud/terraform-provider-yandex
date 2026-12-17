package testhelpers

import (
	"context"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/envlookup"
	yandex_framework "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/providermux"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex"
)

var AccProviders map[string]tfprotov6.ProviderServer
var AccProviderFactories map[string]func() (tfprotov6.ProviderServer, error)

// WARNING!!!! do not use testAccProviderEmptyFolder in tests, that use testAccCheck***Destroy functions.
// testAccCheck***Destroy functions tend to use static testAccProviderServer
var testAccProviderEmptyFolder map[string]tfprotov6.ProviderServer

var testAccProviderServer tfprotov6.ProviderServer
var AccProvider provider.Provider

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
var acceptanceReplayMain func(*testing.M, string) int
var acceptanceReplayTest func(*testing.T, []string, func(func(int) string) resource.TestCase)

func acceptanceTransferRequested() bool {
	return acceptanceReplayMain != nil &&
		(os.Getenv("TF_REPLAY_MODE") != "" || os.Getenv("TF_REPLAY_SA") != "")
}

// RunAcceptanceReplay is the shared TestMain for a package's opt-in tests.
func RunAcceptanceReplay(m *testing.M, test string, other ...string) {
	if AcceptanceReplayMode() != "" || acceptanceTransferRequested() {
		if len(other) != 0 {
			test = selectRegisteredAcceptanceTest(append([]string{test}, other...))
		}
		os.Exit(acceptanceReplayMain(m, test))
	}
	m.Run()
}

// Leave all validation of flags and mode to the overlay once the registered
// test name is known. The hook remains compatible with older overlays.
func selectRegisteredAcceptanceTest(tests []string) string {
	if acceptanceTransferRequested() {
		test := os.Getenv("TF_REPLAY_TEST")
		if slices.Contains(tests, test) {
			return test
		}
		return ""
	}
	if !flag.Parsed() {
		flag.Parse()
	}
	selection := flag.Lookup("test.run").Value.String()
	for _, test := range tests {
		if selection == "^"+regexp.QuoteMeta(test)+"$" {
			return test
		}
	}
	return ""
}

// RunReplayableAcceptance runs one test case with random or recorded inputs.
func RunReplayableAcceptance(t *testing.T, methods []string, testCase func(func(int) string) resource.TestCase) {
	t.Helper()
	if AcceptanceReplayMode() != "" {
		acceptanceReplayTest(t, methods, testCase)
		return
	}
	resource.Test(t, testCase(acctest.RandString))
}

func init() {
	mode := AcceptanceReplayMode()
	if mode != "" && acceptanceReplayMain == nil {
		panic("Acceptance Record/Replay requires the internal overlay")
	}
	if mode != "" && mode != "record" && mode != "replay" {
		panic("Acceptance requires record or replay mode")
	}
	AccProvider = yandex_framework.NewFrameworkProvider()
	testAccProviderFunc, err := NewFrameworkProviderServer(context.Background())
	if err != nil {
		err = fmt.Errorf("initialize acceptance provider: %w", err)
	} else {
		testAccProviderServer = testAccProviderFunc()
	}
	AccProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
		"yandex": func() (tfprotov6.ProviderServer, error) {
			return testAccProviderServer, err
		},
	}

	if mode != "" || acceptanceTransferRequested() {
		// Replay-enabled tests use the configured folder without live discovery.
		// The internal TestMain validates the test before preparing the SDK.
		folderID = os.Getenv("YC_FOLDER_ID")
	} else if os.Getenv("TF_ACC") != "" {
		if err := setTestIDs(); err != nil {
			panic(err)
		}
	}
	//testAccProviderEmptyFolder = map[string]provider.Provider{
	//	"yandex": NewFrameworkProvider(),
	//}
}

// AcceptanceReplayMode returns the explicit opt-in mode for acceptance tests.
func AcceptanceReplayMode() string {
	mode := os.Getenv("TF_ACCEPTANCE_REPLAY_MODE")
	if mode == "off" {
		return ""
	}
	return mode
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
			return
		}
	}
	t.Fatalf("one of the variables: %s must be set for acceptance tests", strings.Join(AccForAuthEnvVars, ", "))
}

func GetExampleFolderName() string {
	return folderName
}

func GetExampleCloudName() string {
	return cloudName
}

func GetExampleRoleID() string {
	return roleID
}

func GetExampleCloudID() string {
	return cloudID
}

func GetExampleOrganizationID() string {
	return organizationID
}

func GetExampleFolderID() string {
	return folderID
}

func GetExampleUserID1() string {
	return userID1
}

func GetExampleUserID2() string {
	return userID2
}

func GetExampleUserLogin1() string {
	return userLogin1
}

func GetExampleUserLogin2() string {
	return userLogin2
}

func GetExampleStorageEndpoint() string {
	return storageEndpoint
}

func GetBillingAccountId() string {
	return os.Getenv("YC_BILLING_TEST_ACCOUNT_ID_1")
}

func setTestIDs() error {
	// init sdk client based on env var
	envEndpoint := os.Getenv("YC_ENDPOINT")
	if envEndpoint == "" {
		envEndpoint = common.DefaultEndpoint
	}
	ctx := context.Background()

	providerConfig := &config.Config{
		ProviderState: config.State{
			Token:                          types.StringValue(os.Getenv("YC_TOKEN")),
			ServiceAccountKeyFileOrContent: types.StringValue(os.Getenv("YC_SERVICE_ACCOUNT_KEY_FILE")),
		},
	}
	credentials, err := providerConfig.Credentials(ctx)
	if err != nil {
		return err
	}

	sdk, err := ycsdk.Build(ctx, options.WithCredentials(credentials), options.WithDiscoveryEndpoint(envEndpoint))
	if err != nil {
		return err
	}

	// setup example ID values for test cases
	cloudID = os.Getenv("YC_CLOUD_ID")
	organizationID = os.Getenv("YC_ORGANIZATION_ID")

	folderID = os.Getenv("YC_FOLDER_ID")
	folder := envlookup.FolderByID(sdk, folderID)
	if folder != nil {
		folderName = folder.Name
		if cloudID == "" {
			cloudID = folder.CloudId
		} else if cloudID != folder.CloudId {
			return fmt.Errorf("Invalid cloud id: %s != %s", cloudID, folder.CloudId)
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

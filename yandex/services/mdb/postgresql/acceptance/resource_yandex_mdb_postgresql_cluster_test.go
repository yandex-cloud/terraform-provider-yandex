package acceptance

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	mdbsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/sdkcommon"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	kmssdk "github.com/yandex-cloud/go-sdk/v2/services/kms/v1"

	kmsfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/kms/testfixtures"

	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	postgresqlsdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/postgresql/v1"

	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"

	svc_postgresql "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/postgresql/pluginsdk"
)

const (
	pgResourceType             = "yandex_mdb_postgresql_cluster"
	pgResourceFoo              = pgResourceType + ".foo"
	pgRestoreBackupId          = "c9qrbucrcvm6a50tblv2:c9q698sst87e4vhkvrsm"
	pgRestoreBackupIdEncrypted = "c9qu0h1fg6rt1jnu62ro:mdb4er3h4lqov20tedc3"
	postgresqlLatestVersion    = "18"
	postgresqlRestoreVersion   = "15"
)

var postgresql_versions = [...]string{"15", "15-1c", "16", "16-1c", "17", "17-1c", "18", "18-1c"}

func mdbPGClusterImportStep(name string) resource.TestStep {
	return resource.TestStep{
		ResourceName:      name,
		ImportState:       true,
		ImportStateVerify: true,
		ImportStateVerifyIgnore: []string{
			"user", // passwords are not returned
			"database",
			"health",                         // volatile value
			"host.0.name",                    // not returned
			"host.1.name",                    // not returned
			"host.2.name",                    // not returned
			"host.3.name",                    // not returned
			"host.0.replication_source_name", // not returned
			"host.1.replication_source_name", // not returned
			"host.2.replication_source_name", // not returned
			"host.3.replication_source_name", // not returned
			"host.0.role",                    // not returned
			"host.1.role",                    // not returned
			"host.2.role",                    // not returned
			"host.3.role",                    // not returned
			"host_master_name",               // not returned
		},
	}
}

// pgIgnoredHostAttrs are host attributes not verified after import: they are not returned by the API.
// Every other host attribute, including the ones added to the schema later, is compared.
var pgIgnoredHostAttrs = map[string]bool{
	"name":                    true,
	"replication_source_name": true,
	"role":                    true,
}

// mdbPGClusterImportStepCompareHostsByFQDN is an import step for clusters with several hosts in the same zone.
//
// There is no config on import, so the provider returns hosts in the API order, which is not
// the config order used in the state after apply. Hosts of the same zone are indistinguishable,
// so their indexes may swap and index based verification becomes flaky. Such hosts are excluded
// from ImportStateVerify and compared by FQDN instead: savedHosts must be filled with
// testAccPGSaveHostAttrs in the preceding step.
func mdbPGClusterImportStepCompareHostsByFQDN(name string, savedHosts *map[string]map[string]string) resource.TestStep {
	step := mdbPGClusterImportStep(name)
	step.ImportStateVerifyIgnore = append(step.ImportStateVerifyIgnore, "host.")
	step.ImportStateCheck = func(states []*terraform.InstanceState) error {
		resourceType := strings.SplitN(name, ".", 2)[0]

		var importedState *terraform.InstanceState
		for _, state := range states {
			if state.Ephemeral.Type == resourceType {
				importedState = state
				break
			}
		}
		if importedState == nil {
			return fmt.Errorf("imported state of %s not found", name)
		}

		importedHosts, err := pgHostsFromStateAttrs(importedState.Attributes)
		if err != nil {
			return err
		}

		expectedHosts := *savedHosts
		if len(importedHosts) != len(expectedHosts) {
			return fmt.Errorf("got %d hosts after import, expected %d", len(importedHosts), len(expectedHosts))
		}

		for fqdn, expectedHost := range expectedHosts {
			importedHost, ok := importedHosts[fqdn]
			if !ok {
				return fmt.Errorf("host %s is missing after import", fqdn)
			}

			for _, attr := range pgHostAttrNames(expectedHost, importedHost) {
				if importedHost[attr] != expectedHost[attr] {
					return fmt.Errorf(
						"host %s: attribute %q is %q after import, expected %q",
						fqdn, attr, importedHost[attr], expectedHost[attr],
					)
				}
			}
		}

		return nil
	}

	return step
}

// pgHostsFromStateAttrs reads host attributes from flatmapped resource state, keyed by host FQDN.
// All attributes of a host are read except pgIgnoredHostAttrs.
func pgHostsFromStateAttrs(attrs map[string]string) (map[string]map[string]string, error) {
	hostsCount, err := strconv.Atoi(attrs["host.#"])
	if err != nil {
		return nil, fmt.Errorf("failed to read hosts count: %w", err)
	}

	hosts := make(map[string]map[string]string, hostsCount)
	for i := 0; i < hostsCount; i++ {
		prefix := fmt.Sprintf("host.%d.", i)

		fqdn := attrs[prefix+"fqdn"]
		if fqdn == "" {
			return nil, fmt.Errorf("host %d has no fqdn", i)
		}

		host := make(map[string]string)
		for key, value := range attrs {
			attr, ok := strings.CutPrefix(key, prefix)
			// the first segment is the attribute itself, the rest is a nested block, if any
			if !ok || pgIgnoredHostAttrs[strings.SplitN(attr, ".", 2)[0]] {
				continue
			}
			host[attr] = value
		}
		hosts[fqdn] = host
	}

	return hosts, nil
}

// pgHostAttrNames returns the sorted union of attribute names of the given hosts,
// so an attribute present on one side only is compared too.
func pgHostAttrNames(hosts ...map[string]string) []string {
	unique := make(map[string]struct{})
	for _, host := range hosts {
		for attr := range host {
			unique[attr] = struct{}{}
		}
	}

	names := make([]string, 0, len(unique))
	for attr := range unique {
		names = append(names, attr)
	}
	sort.Strings(names)

	return names
}

// testAccPGSaveHostAttrs saves cluster host attributes to compare them with the imported ones.
func testAccPGSaveHostAttrs(resourceName string, savedHosts *map[string]map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", resourceName)
		}

		hosts, err := pgHostsFromStateAttrs(rs.Primary.Attributes)
		if err != nil {
			return err
		}

		*savedHosts = hosts

		return nil
	}
}

// Test that a PostgreSQL Cluster can be created, updated and destroyed
func TestAccMDBPostgreSQLCluster_full(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	advancedMode := !strings.HasSuffix(version, "-1c")
	log.Printf("TestAccMDBPostgreSQLCluster_full: version %s", version)
	var cluster postgresql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-postgresql-cluster-full")
	clusterResource := pgResourceFoo
	pgDesc := "PostgreSQL Cluster Terraform Test"
	pgDesc2 := "PostgreSQL Cluster Terraform Test Updated"
	folderID := acceptance.FolderID()
	var hostNames *[]string = new([]string)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBPGClusterDestroy,
		Steps: []resource.TestStep{
			// 1. Create PostgreSQL Cluster
			{
				Config: testAccMDBPGClusterConfigMain(clusterName, pgDesc, "PRESTABLE", version, 10, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "folder_id", folderID),
					resource.TestCheckResourceAttr(clusterResource, "description", pgDesc),
					resource.TestCheckResourceAttr(clusterResource, "database.0.lc_collate", "en_US.UTF-8"),
					resource.TestCheckResourceAttr(clusterResource, "database.0.lc_type", "en_US.UTF-8"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.web_sql", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.serverless", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.data_lens", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.data_transfer", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.yandex_query", "true"),
					resource.TestCheckResourceAttrSet(clusterResource, "host.0.fqdn"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.assign_public_ip", "false"),
					testAccCheckMDBPGClusterContainsLabel(&cluster, "test_key", "test_value"),
					testAccCheckMDBPGClusterHasResources(&cluster, "s2.micro", "network-ssd", 10737418240),
					suite.testAccCheckMDBPGClusterHasUsers(clusterResource, map[string][]string{"alice": {"testdb"}}),
					suite.testAccCheckMDBPGClusterHasDatabases(clusterResource, []string{"testdb"}),
					statecheck.CheckCreatedAtAttr(clusterResource),
					resource.TestCheckResourceAttr(clusterResource, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.day", "SAT"),
					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.hour", "12"),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "true"),
					suite.testAccPGGetHostNames(clusterResource, hostNames),
					resource.TestCheckNoResourceAttr(pgResourceFoo, "disk_encryption_key_id"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 3. uncheck 'deletion_protection'
			{
				Config: testAccMDBPGClusterConfigMain(clusterName, pgDesc, "PRESTABLE", version, 10, false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "false"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 5. check 'deletion_protection'
			{
				Config: testAccMDBPGClusterConfigMain(clusterName, pgDesc, "PRESTABLE", version, 10, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "true"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 7. trigger deletion by changing environment
			{
				Config:      testAccMDBPGClusterConfigMain(clusterName, pgDesc, "PRODUCTION", version, 10, true),
				ExpectError: regexp.MustCompile(".*The operation was rejected because cluster has 'deletion_protection' = ON.*"),
			},
			// 8. uncheck 'deletion_protection'
			{
				Config: testAccMDBPGClusterConfigMain(clusterName, pgDesc, "PRESTABLE", version, 10, false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "false"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 10. Change some options
			{
				Config: testAccMDBPGClusterConfigUpdated(clusterName, pgDesc2, version, 18, true, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "folder_id", folderID),
					resource.TestCheckResourceAttr(clusterResource, "description", pgDesc2),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.web_sql", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.serverless", "false"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.data_lens", "false"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.data_transfer", "false"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.yandex_query", "false"),
					resource.TestCheckResourceAttrSet(clusterResource, "host.0.fqdn"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.assign_public_ip", "true"),
					testAccCheckMDBPGClusterContainsLabel(&cluster, "new_key", "new_value"),
					testAccCheckMDBPGClusterHasResources(&cluster, "s2.micro", "network-ssd", 19327352832),
					testAccCheckMDBPGClusterHasPoolerConfig(&cluster, "TRANSACTION", false),
					suite.testAccCheckMDBPGClusterHasUsers(clusterResource, map[string][]string{"alice": {"testdb", "newdb"}, "bob": {"newdb", "fornewuserdb"}}),
					suite.testAccCheckClusterSettingsAccessWebSQL(clusterResource),
					suite.testAccCheckClusterSettingsPerformanceDiagnostics(clusterResource, true, advancedMode),
					suite.testAccCheckConnLimitUpdateUserSettings(clusterResource),
					suite.testAccCheckMDBPGClusterHasDatabases(clusterResource, []string{"testdb", "newdb", "fornewuserdb"}),
					suite.testAccCheckSettingsUpdateUserSettings(clusterResource),
					suite.testAccCheckPostgresqlConfigUpdate(clusterResource, version),
					statecheck.CheckCreatedAtAttr(clusterResource),
					resource.TestCheckResourceAttr(clusterResource, "security_group_ids.#", "2"),
					suite.testAccPGCompareHostNames(clusterResource, hostNames),

					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.day", "WED"),
					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.hour", "22"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.backup_retain_period_days", "12"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.managed_repack.0.enabled", "true"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 12. Omitting the computed pooler_config block preserves existing settings.
			{
				Config: testAccMDBPGClusterConfigUpdated_removePoolerConfig(clusterName, pgDesc2, version, 18),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					testAccCheckMDBPGClusterHasPoolerConfig(&cluster, "TRANSACTION", false),
					resource.TestCheckResourceAttr(clusterResource, "config.0.pooler_config.0.pooling_mode", "TRANSACTION"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.pooler_config.0.pooler_pool_discard", "false"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 14. Drop a database and change the owner of the one following it in the list.
			// Ownership transfer moves the permission on fornewuserdb from bob to alice, so the config follows it.
			{
				Config: testAccMDBPGClusterConfigDropDatabaseAndChangeOwner(clusterName, pgDesc2, version, 18),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					suite.testAccCheckMDBPGClusterHasDatabases(clusterResource, []string{"testdb", "fornewuserdb"}),
					suite.testAccCheckMDBPostgreSQLDatabaseHasOwner(t, "fornewuserdb", "alice"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 16. Check it is possible to drop users and dbs
			{
				Config: testAccMDBPGClusterConfigCheckUsersAndDBsDropping(clusterName, pgDesc2, version, 18),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "folder_id", folderID),
					resource.TestCheckResourceAttr(clusterResource, "description", pgDesc2),
					suite.testAccCheckMDBPGClusterHasUsers(clusterResource, map[string][]string{"alice": {"testdb"}}),
					suite.testAccCheckMDBPGClusterHasDatabases(clusterResource, []string{"testdb"}),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 18. Check if description can be set to null
			{
				Config: testAccMDBPGClusterConfigUpdated(clusterName, "", version, 18, true, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "description", ""),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 20. Decrease disk size (nothing changes)
			{
				Config: testAccMDBPGClusterConfigUpdated(clusterName, "", version, 16, true, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					testAccCheckMDBPGClusterHasResources(&cluster, "s2.micro", "network-ssd", 19327352832),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// 22. Disable performanse diagnostic and managed repack
			{
				Config: testAccMDBPGClusterConfigUpdated(clusterName, "", version, 16, false, false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckClusterSettingsPerformanceDiagnostics(clusterResource, false, false),
					resource.TestCheckResourceAttr(clusterResource, "config.0.managed_repack.0.enabled", "false"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
		},
	})
}

func testAccPGListHosts(ctx context.Context, config *providerconfig.Config, clusterID string) ([]*postgresql.Host, error) {
	client := postgresqlsdk.NewClusterClient(config.SDK)
	var hosts []*postgresql.Host
	var pageToken string
	for {
		response, err := client.ListHosts(ctx, &postgresql.ListClusterHostsRequest{
			ClusterId: clusterID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
			PageToken: pageToken,
		})
		if err != nil {
			return nil, err
		}
		hosts = append(hosts, response.Hosts...)
		if response.NextPageToken == "" {
			return hosts, nil
		}
		pageToken = response.NextPageToken
	}
}

func (suite testSuite) testAccPGGetHostNames(resource string, hostNames *[]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resource]
		if !ok {
			return fmt.Errorf("Not found: %s", resource)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		hosts, err := testAccPGListHosts(context.Background(), config, rs.Primary.ID)
		if err != nil {
			return err
		}

		for _, host := range hosts {
			*hostNames = append(*hostNames, host.Name)
		}

		return nil
	}
}

func (suite testSuite) testAccPGCompareHostNames(resource string, oldHosts *[]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resource]
		if !ok {
			return fmt.Errorf("Not found: %s", resource)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		currentHosts, err := testAccPGListHosts(context.Background(), config, rs.Primary.ID)
		if err != nil {
			return err
		}

		oldMap := make(map[string]struct{})

		for _, host := range *oldHosts {
			oldMap[host] = struct{}{}
		}

		miss := 0
		for _, host := range currentHosts {
			if _, ok := oldMap[host.Name]; !ok {
				miss++
			}
		}

		if miss > len(currentHosts)-len(*oldHosts) {
			return fmt.Errorf("some PostgreSQL host names changed")
		}

		return nil
	}
}

// Test that a PostgreSQL HA Cluster can be created, updated and destroyed
func TestAccMDBPostgreSQLCluster_HAWithoutNames_update(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	log.Printf("TestAccMDBPostgreSQLCluster_HAWithoutNames_update: version %s", version)
	var cluster postgresql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-postgresql-cluster-update")
	clusterResource := "yandex_mdb_postgresql_cluster.ha_cluster"
	var hostNames *[]string = new([]string)
	savedHosts := new(map[string]map[string]string)

	configWithTLS := func(clientTLSMode string) string {
		return testAccMDBPGClusterConfigHA(clusterName, version, clientTLSMode)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBPGClusterDestroy,
		Steps: []resource.TestStep{
			{
				Config: configWithTLS(""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(clusterResource, "config.0.client_tls_mode", "CLIENT_TLS_MODE_REQUIRE"),
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 3),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttrSet(clusterResource, "host.0.fqdn"),
					resource.TestCheckResourceAttrSet(clusterResource, "host.1.fqdn"),
					resource.TestCheckResourceAttrSet(clusterResource, "host.2.fqdn"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.zone", "ru-central1-a"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.zone", "ru-central1-d"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.zone", "ru-central1-d"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.type", "ANYTIME"),
					statecheck.CheckCreatedAtAttr(clusterResource),
					suite.testAccPGGetHostNames(clusterResource, hostNames),
					testAccPGSaveHostAttrs(clusterResource, savedHosts),
				),
			},
			// Set ALLOW explicitly after creation with the API default.
			{
				Config: configWithTLS("CLIENT_TLS_MODE_ALLOW"),
				Check:  resource.TestCheckResourceAttr(clusterResource, "config.0.client_tls_mode", "CLIENT_TLS_MODE_ALLOW"),
			},
			mdbPGClusterImportStepCompareHostsByFQDN(clusterResource, savedHosts),
			{
				Config: testAccMDBPGClusterConfigHAChangePublicIP(clusterName, version),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 3),
					resource.TestCheckResourceAttr(clusterResource, "host.0.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.type", "ANYTIME"),
					suite.testAccPGCompareHostNames(clusterResource, hostNames),
				),
			},
		},
	})
}

// Test that a PostgreSQL HA named Cluster can be created, updated and destroyed
func TestAccMDBPostgreSQLCluster_HAWithNames_update(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	log.Printf("TestAccMDBPostgreSQLCluster_HAWithNames_update: version %s", version)
	var cluster postgresql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-postgresql-cluster-names-update")
	clusterResource := "yandex_mdb_postgresql_cluster.ha_cluster_with_names"
	var hostNames *[]string = new([]string)
	// Multiple hosts share each zone, so they are compared by FQDN after import
	savedHosts := new(map[string]map[string]string)

	failoverStep := func(master, description string) resource.TestStep {
		return resource.TestStep{
			Config: testAccMDBPGClusterConfigHANamedSwitchMaster(clusterName, version, master, description, ""),
			Check: resource.ComposeTestCheckFunc(
				suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 4),
				resource.TestCheckResourceAttr(clusterResource, "description", description),
				resource.TestCheckResourceAttr(clusterResource, "host_master_name", master),
				suite.testAccPGCheckMaster(clusterResource, master),
			),
		}
	}

	configWithTLS := func(clientTLSMode string) string {
		return testAccMDBPGClusterConfigHANamedSwitchMaster(clusterName, version, "na", "PostgreSQL HA Cluster Terraform Test", clientTLSMode)
	}
	tlsStep := func(mode string) resource.TestStep {
		return resource.TestStep{
			Config: configWithTLS(mode),
			Check:  resource.TestCheckResourceAttr(clusterResource, "config.0.client_tls_mode", "CLIENT_TLS_MODE_REQUIRE"),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBPGClusterDestroy,
		Steps: []resource.TestStep{
			// 1. Create PostgreSQL Cluster
			{
				Config: configWithTLS("CLIENT_TLS_MODE_ALLOW"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(clusterResource, "config.0.client_tls_mode", "CLIENT_TLS_MODE_ALLOW"),
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 4),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "host_master_name", "na"),
					suite.testAccPGCheckMaster(clusterResource, "na"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.name", "na"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.name", "nd"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.name", "nb"),
					resource.TestCheckResourceAttr(clusterResource, "host.3.name", "nc"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "host.3.assign_public_ip", "false"),
					suite.testAccPGGetHostNames(clusterResource, hostNames),
					testAccPGSaveHostAttrs(clusterResource, savedHosts),
				),
			},
			// Update TLS independently, then verify that omitting it preserves REQUIRE.
			tlsStep("CLIENT_TLS_MODE_REQUIRE"),
			tlsStep(""),
			mdbPGClusterImportStepCompareHostsByFQDN(clusterResource, savedHosts),
			// Switch master on the same hosts, then update only the description.
			failoverStep("nb", "PostgreSQL HA Cluster Terraform Test"),
			failoverStep("nb", "Updated PostgreSQL HA Cluster Terraform Test"),
			// 7. Change Public IP
			{
				Config: testAccMDBPGClusterConfigHANamedChangePublicIP(clusterName, version),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 4),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "host.0.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(clusterResource, "host.3.assign_public_ip", "true"),
					suite.testAccPGCompareHostNames(clusterResource, hostNames),
					testAccPGSaveHostAttrs(clusterResource, savedHosts),
				),
			},
			mdbPGClusterImportStepCompareHostsByFQDN(clusterResource, savedHosts),
			// 9. Set cascade replication
			{
				Config: testAccMDBPGClusterConfigHANamedWithCascade(clusterName, version),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 4),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttrSet(clusterResource, "host.2.replication_source"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.replication_source_name", "na"),
					resource.TestCheckResourceAttrSet(clusterResource, "host.3.replication_source"),
					resource.TestCheckResourceAttr(clusterResource, "host.3.replication_source_name", "nb"),
					testAccPGSaveHostAttrs(clusterResource, savedHosts),
				),
			},
			mdbPGClusterImportStepCompareHostsByFQDN(clusterResource, savedHosts),
			// 11. Unset cascade replication
			{
				Config: testAccMDBPGClusterConfigHANamedChangePublicIP(clusterName, version),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 4),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "host.1.replication_source", ""),
					resource.TestCheckResourceAttr(clusterResource, "host.1.replication_source_name", ""),
					resource.TestCheckResourceAttr(clusterResource, "host.3.replication_source", ""),
					resource.TestCheckResourceAttr(clusterResource, "host.3.replication_source_name", ""),
					testAccPGSaveHostAttrs(clusterResource, savedHosts),
				),
			},
			mdbPGClusterImportStepCompareHostsByFQDN(clusterResource, savedHosts),
			// 13. Delete last host
			{
				Config: testAccMDBPGClusterConfigHANamedDeleteLastHost(clusterName, version),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 3),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "host.0.name", "na"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.name", "nd"),
					resource.TestCheckResourceAttr(clusterResource, "host.2.name", "nb"),
					testAccPGSaveHostAttrs(clusterResource, savedHosts),
				),
			},
			mdbPGClusterImportStepCompareHostsByFQDN(clusterResource, savedHosts), // 14
			// 15. delete first host
			{
				Config: testAccMDBPGClusterConfigHANamedDeleteFirstHost(clusterName, version),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 2),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "host.0.name", "nd"),
					resource.TestCheckResourceAttr(clusterResource, "host.1.name", "nb"),
					testAccPGSaveHostAttrs(clusterResource, savedHosts),
				),
			},
			mdbPGClusterImportStepCompareHostsByFQDN(clusterResource, savedHosts),
		},
	})
}

func (suite testSuite) testAccPGCheckMaster(resourceName, master string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[resourceName]
		if rs == nil || rs.Primary == nil || rs.Primary.ID == "" {
			return fmt.Errorf("missing cluster ID for %s", resourceName)
		}
		config, err := acceptance.PluginSDKConfig(suite.t)
		if err != nil {
			return err
		}
		hosts, err := testAccPGListHosts(context.Background(), config, rs.Primary.ID)
		if err != nil {
			return err
		}
		for _, host := range hosts {
			if host.Role == postgresql.Host_MASTER {
				return resource.TestCheckTypeSetElemNestedAttrs(resourceName, "host.*", map[string]string{
					"name": master,
					"fqdn": host.Name,
				})(s)
			}
		}
		return fmt.Errorf("no master reported for PostgreSQL cluster %s", rs.Primary.ID)
	}
}

// Test that PostgreSQL cluster can be restored
func TestAccMDBPostgreSQLCluster_restore(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var cluster postgresql.Cluster
	clusterResource := pgResourceFoo
	clusterName := acctest.RandomWithPrefix("postgresql-restored-cluster")
	folderId := acceptance.FolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBPGClusterDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccMDBPGClusterConfigRestore(clusterName, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),

					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "folder_id", folderId),
					resource.TestCheckResourceAttr(clusterResource, "description", "PostgreSQL Cluster Restore Test"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.web_sql", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.serverless", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.data_lens", "true"),
					resource.TestCheckResourceAttr(clusterResource, "config.0.access.0.data_transfer", "true"),
					resource.TestCheckResourceAttrSet(clusterResource, "host.0.fqdn"),
					testAccCheckMDBPGClusterContainsLabel(&cluster, "test_key", "test_value"),
					testAccCheckMDBPGClusterHasResources(&cluster, "s2.micro", "network-ssd", 10737418240),
					suite.testAccCheckMDBPGClusterHasUsers(clusterResource, map[string][]string{"alice": {"testdb"}}),
					suite.testAccCheckMDBPGClusterHasDatabases(clusterResource, []string{"testdb"}),
					statecheck.CheckCreatedAtAttr(clusterResource),
					resource.TestCheckResourceAttr(clusterResource, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "true"),
					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.day", "SAT"),
					resource.TestCheckResourceAttr(clusterResource, "maintenance_window.0.hour", "12"),
					resource.TestCheckNoResourceAttr(pgResourceFoo, "disk_encryption_key_id"),
				),
			},
			// Uncheck deletion_protection
			{
				Config: testAccMDBPGClusterConfigRestore(clusterName, false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),

					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "false"),
				),
			},
		},
	})
}

// Test that encrypted PostgreSQL Cluster can be created and destroyed
func TestAccMDBPostgreSQLCluster_diskEncryption_create(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	log.Printf("TestAccMDBPostgreSQLCluster_diskEncryption_create: version %s", version)
	var cluster postgresql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-postgresql-disk-encryption-create")
	pgDesc := "PostgreSQL Cluster With Disk Encryption Terraform Test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBPGClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBPGClusterDiskEncrypted(clusterName, pgDesc, "PRESTABLE", version, 10),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(pgResourceFoo, &cluster, 1),
					resource.TestCheckResourceAttrSet(pgResourceFoo, "disk_encryption_key_id"),
				),
			},
			mdbPGClusterImportStep(pgResourceFoo),
		},
	})
}

// Test that encrypted PostgreSQL Cluster can restore and remove encryption
func TestAccMDBPostgreSQLCluster_dropDiskEncryption(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	log.Printf("TestAccMDBPostgreSQLCluster_dropDiskEncryption: version %s", version)
	var cluster postgresql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-postgresql-drop-disk-encryption")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBPGClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBPGClusterConfigRestoreDropEncryption(clusterName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(pgResourceFoo, &cluster, 1),
					resource.TestCheckNoResourceAttr(pgResourceFoo, "disk_encryption_key_id"),
				),
			},
		},
	})
}

// Test that encrypted PostgreSQL Cluster can be restored with encryption
func TestAccMDBPostgreSQLCluster_addDiskEncryption(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	log.Printf("TestAccMDBPostgreSQLCluster_addDiskEncryption: version %s", version)
	var cluster postgresql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-postgresql-add-disk-encryption")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBPGClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBPGClusterConfigRestoreAddEncryption(clusterName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(pgResourceFoo, &cluster, 1),
					resource.TestCheckResourceAttrSet(pgResourceFoo, "disk_encryption_key_id"),
				),
			},
		},
	})
}

func (suite testSuite) testAccCheckMDBPGClusterDestroy(s *terraform.State) error {
	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return configErr
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != pgResourceType {
			continue
		}

		_, err := postgresqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &postgresql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})

		if err == nil {
			return fmt.Errorf("PostgreSQL Cluster still exists")
		}
	}

	return nil
}

func (suite testSuite) testAccCheckMDBPGClusterExists(n string, r *postgresql.Cluster, hosts int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		found, err := postgresqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &postgresql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("PostgreSQL Cluster not found")
		}

		*r = *found

		resp, err := postgresqlsdk.NewClusterClient(config.SDK).ListHosts(context.Background(), &postgresql.ListClusterHostsRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}

		if len(resp.Hosts) != hosts {
			return fmt.Errorf("Expected %d hosts, got %d", hosts, len(resp.Hosts))
		}

		return nil
	}
}

func testAccCheckMDBPGClusterHasResources(r *postgresql.Cluster, resourcePresetID string, diskType string, diskSize int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := r.Config.Resources
		if rs.ResourcePresetId != resourcePresetID {
			return fmt.Errorf("Expected resource preset id '%s', got '%s'", resourcePresetID, rs.ResourcePresetId)
		}
		if rs.DiskTypeId != diskType {
			return fmt.Errorf("Expected disk type '%s', got '%s'", diskType, rs.DiskTypeId)
		}
		if rs.DiskSize != diskSize {
			return fmt.Errorf("Expected disk size '%d', got '%d'", diskSize, rs.DiskSize)
		}
		return nil
	}
}

func testAccCheckMDBPGClusterHasPoolerConfig(r *postgresql.Cluster, poolingMode string, poolDiscard bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := r.Config.PoolerConfig
		if rs == nil {
			return fmt.Errorf("Expected pooling mode %v, pool discard %v, got empty pooler config", poolingMode, poolDiscard)
		}

		if rs.PoolDiscard.GetValue() != poolDiscard {
			return fmt.Errorf("Expected pool discard %v, got %v", poolDiscard, rs.PoolDiscard.GetValue())
		}

		if rs.PoolingMode.String() != poolingMode {
			return fmt.Errorf("Expected pooling mode %v, got %v", poolingMode, rs.PoolingMode.String())
		}

		return nil
	}
}

func (suite testSuite) testAccCheckMDBPGClusterHasUsers(r string, perms map[string][]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := postgresqlsdk.NewUserClient(config.SDK).List(context.Background(), &postgresql.ListUsersRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		users := resp.Users

		if len(users) != len(perms) {
			return fmt.Errorf("Expected %d users, found %d", len(perms), len(users))
		}

		for _, u := range users {
			ps, ok := perms[u.Name]
			if !ok {
				return fmt.Errorf("Unexpected user: %s", u.Name)
			}

			ups := []string{}
			for _, p := range u.Permissions {
				ups = append(ups, p.DatabaseName)
			}

			sort.Strings(ps)
			sort.Strings(ups)
			if fmt.Sprintf("%v", ps) != fmt.Sprintf("%v", ups) {
				return fmt.Errorf("User %s has wrong permissions, %v. Expected %v", u.Name, ups, ps)
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckClusterSettingsAccessWebSQL(r string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		found, err := postgresqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &postgresql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if !found.Config.Access.WebSql {
			return fmt.Errorf("Cluster Config.Access.WebSql must be enabled, current %v",
				found.Config.Access.WebSql)
		}

		return nil
	}
}

func (suite testSuite) testAccCheckClusterSettingsPerformanceDiagnostics(r string, enabled, advancedMode bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		found, err := postgresqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &postgresql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Config.PerformanceDiagnostics.Enabled != enabled {
			return fmt.Errorf("Cluster Config.PerformanceDiagnostics.Enabled must be %v, current %v",
				enabled, found.Config.PerformanceDiagnostics.Enabled)
		}

		if found.Config.PerformanceDiagnostics.AdvancedMode != advancedMode {
			return fmt.Errorf("Cluster Config.PerformanceDiagnostics.AdvancedMode must be %v, current %v",
				advancedMode, found.Config.PerformanceDiagnostics.AdvancedMode)
		}

		if found.Config.PerformanceDiagnostics.SessionsSamplingInterval != 9 {
			return fmt.Errorf("Cluster Config.PerformanceDiagnostics.SessionsSamplingInterval must be 9, current %v",
				found.Config.PerformanceDiagnostics.SessionsSamplingInterval)
		}

		if found.Config.PerformanceDiagnostics.StatementsSamplingInterval != 60 {
			return fmt.Errorf("Cluster Config.PerformanceDiagnostics.SessionsSamplingInterval must be 8, current %v",
				found.Config.PerformanceDiagnostics.StatementsSamplingInterval)
		}

		return nil
	}
}

var defaultUserSettings = map[string]interface{}{
	"conn_limit": int64(50),
}

var testAccMDBPGClusterConfigUpdatedCheckConnLimitMap = map[string]int64{
	"alice": 42,
}

func (suite testSuite) testAccCheckConnLimitUpdateUserSettings(r string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := postgresqlsdk.NewUserClient(config.SDK).List(context.Background(), &postgresql.ListUsersRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}

		defaultConnLimit := defaultUserSettings["conn_limit"].(int64)
		for _, user := range resp.Users {
			v, ok := testAccMDBPGClusterConfigUpdatedCheckConnLimitMap[user.Name]
			if ok {
				if user.ConnLimit != v {
					return fmt.Errorf("Field 'conn_limit' wasn`t changed for user %s with value %d ",
						user.Name, user.ConnLimit)
				}
			} else if user.ConnLimit != defaultConnLimit {
				return fmt.Errorf("Unmodified field 'conn_limit' was changed for user %s with value %d ",
					user.Name, user.ConnLimit)
			}
		}
		return nil
	}
}

var defaultTransactionIsolationPerUser = map[string]postgresql.UserSettings_TransactionIsolation{
	"alice": postgresql.UserSettings_TRANSACTION_ISOLATION_READ_UNCOMMITTED,
	"bob":   postgresql.UserSettings_TRANSACTION_ISOLATION_READ_COMMITTED,
}

func (suite testSuite) testAccCheckSettingsUpdateUserSettings(r string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := postgresqlsdk.NewUserClient(config.SDK).List(context.Background(), &postgresql.ListUsersRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}

		for _, user := range resp.Users {
			v, ok := defaultTransactionIsolationPerUser[user.Name]
			if ok {
				if user.Settings.DefaultTransactionIsolation != v {
					return fmt.Errorf("Field 'settings.default_transaction_isolation' wasn`t changed for user %s with value %d ",
						user.Name, user.Settings.DefaultTransactionIsolation)
				}
				if user.Settings.LogMinDurationStatement.GetValue() != 5000 {
					return fmt.Errorf("Field 'settings.log_min_duration_statement' wasn`t changed for user %s with value %d ",
						user.Name, user.Settings.LogMinDurationStatement.GetValue())
				}
			}
		}
		return nil
	}
}

func (suite testSuite) testAccCheckPostgresqlConfigUpdate(r, version string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		cluster, err := postgresqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &postgresql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		userConfig, err := clusterSettings(cluster, version)
		if err != nil {
			panic(err)
		}

		if userConfig.maxConnections != 395 {
			return fmt.Errorf("Field 'config.postgresql_config.max_connections' wasn`t changed for with value 395. Current value is %v", userConfig.maxConnections)
		}

		if !userConfig.enableParallelHash {
			return fmt.Errorf("Field 'config.postgresql_config.enable_parallel_hash' wasn`t changed for with value true. Current value is %v", userConfig.enableParallelHash)
		}

		if userConfig.autovacuumVacuumScaleFactor != 0.34 {
			return fmt.Errorf("Field 'config.postgresql_config.autovacuum_vacuum_scale_factor' wasn`t changed for with value 0.34. Current value is %v", userConfig.autovacuumVacuumScaleFactor)
		}

		if userConfig.defaultTransactionIsolation != 1 {
			return fmt.Errorf("Field 'config.postgresql_config.default_transaction_isolation' wasn`t changed for with value 1. Current value is %v", userConfig.defaultTransactionIsolation)
		}

		mdbPGSettingsFieldsInfo, err := svc_postgresql.GetMdbPGSettingsFieldsInfo(version)
		if err != nil {
			return err
		}

		splNames, _ := mdbPGSettingsFieldsInfo.IntSliceToString("shared_preload_libraries", userConfig.sharedPreloadLibraries)
		if splNames != "SHARED_PRELOAD_LIBRARIES_AUTO_EXPLAIN,SHARED_PRELOAD_LIBRARIES_PG_HINT_PLAN" {
			return fmt.Errorf("Field 'config.postgresql_config.shared_preload_libraries' wasn`t changed for with value [SHARED_PRELOAD_LIBRARIES_AUTO_EXPLAIN, SHARED_PRELOAD_LIBRARIES_PG_HINT_PLAN]. Current value is %v", splNames)
		}

		if userConfig.synchronousCommit != 5 {
			return fmt.Errorf("Field 'config.postgresql_config.synchronous_commit' wasn`t changed for with value 5. Current value is %v", userConfig.synchronousCommit)
		}

		return nil
	}
}

type clusterSettingsResult struct {
	maxConnections              int64
	enableParallelHash          bool
	autovacuumVacuumScaleFactor float64
	defaultTransactionIsolation int32
	sharedPreloadLibraries      []int32
	synchronousCommit           int32
}

func clusterSettings(cluster *postgresql.Cluster, version string) (*clusterSettingsResult, error) {
	switch version {
	case "15":
		userConfig := cluster.Config.GetPostgresqlConfig_15().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "15-1c":
		userConfig := cluster.Config.GetPostgresqlConfig_15_1C().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "16":
		userConfig := cluster.Config.GetPostgresqlConfig_16().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "16-1c":
		userConfig := cluster.Config.GetPostgresqlConfig_16_1C().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "17":
		userConfig := cluster.Config.GetPostgresqlConfig_17().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "17-1c":
		userConfig := cluster.Config.GetPostgresqlConfig_17_1C().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "18":
		userConfig := cluster.Config.GetPostgresqlConfig_18().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "18-1c":
		userConfig := cluster.Config.GetPostgresqlConfig_18_1C().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "19":
		userConfig := cluster.Config.GetPostgresqlConfig_19().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	case "19-1c":
		userConfig := cluster.Config.GetPostgresqlConfig_19_1C().UserConfig
		sharedPreloadLibraries := []int32{}
		for _, v := range userConfig.SharedPreloadLibraries {
			sharedPreloadLibraries = append(sharedPreloadLibraries, int32(v.Number()))
		}
		return &clusterSettingsResult{
			maxConnections:              userConfig.MaxConnections.GetValue(),
			enableParallelHash:          userConfig.EnableParallelHash.GetValue(),
			autovacuumVacuumScaleFactor: userConfig.AutovacuumVacuumScaleFactor.GetValue(),
			defaultTransactionIsolation: int32(userConfig.DefaultTransactionIsolation),
			sharedPreloadLibraries:      sharedPreloadLibraries,
			synchronousCommit:           int32(userConfig.SynchronousCommit.Number()),
		}, nil
	}
	return nil, fmt.Errorf("Add PostgreSQL %s settings to tests", version)
}

func (suite testSuite) testAccCheckMDBPGClusterHasDatabases(r string, databases []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := postgresqlsdk.NewDatabaseClient(config.SDK).List(context.Background(), &postgresql.ListDatabasesRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		dbs := []string{}
		for _, d := range resp.Databases {
			dbs = append(dbs, d.Name)
		}

		if len(dbs) != len(databases) {
			return fmt.Errorf("Expected %d dbs, found %d", len(databases), len(dbs))
		}

		sort.Strings(dbs)
		sort.Strings(databases)
		if fmt.Sprintf("%v", dbs) != fmt.Sprintf("%v", databases) {
			return fmt.Errorf("Cluster has wrong databases, %v. Expected %v", dbs, databases)
		}

		return nil
	}
}

func testAccCheckMDBPGClusterContainsLabel(r *postgresql.Cluster, key string, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		v, ok := r.Labels[key]
		if !ok {
			return fmt.Errorf("Expected label with key '%s' not found", key)
		}
		if v != value {
			return fmt.Errorf("Incorrect label value for key '%s': expected '%s' but found '%s'", key, value, v)
		}
		return nil
	}
}

const pgVPCDependencies = `
resource "yandex_vpc_network" "mdb-pg-test-net" {}

resource "yandex_vpc_subnet" "mdb-pg-test-subnet-d" {
  zone           = "ru-central1-d"
  network_id     = yandex_vpc_network.mdb-pg-test-net.id
  v4_cidr_blocks = ["10.3.0.0/24"]
}

resource "yandex_vpc_security_group" "mdb-pg-test-sg-x" {
  network_id     = yandex_vpc_network.mdb-pg-test-net.id
  ingress {
    protocol          = "ANY"
    description       = "Allow incoming traffic from members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
  egress {
    protocol          = "ANY"
    description       = "Allow outgoing traffic to members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
}

resource "yandex_vpc_security_group" "mdb-pg-test-sg-y" {
  network_id     = yandex_vpc_network.mdb-pg-test-net.id
  
  ingress {
    protocol          = "ANY"
    description       = "Allow incoming traffic from members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
  egress {
    protocol          = "ANY"
    description       = "Allow outgoing traffic to members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
}
`

const pgVPCDependenciesMultiZone = pgVPCDependencies + `
resource "yandex_vpc_subnet" "mdb-pg-test-subnet-a" {
  zone           = "ru-central1-a"
  network_id     = yandex_vpc_network.mdb-pg-test-net.id
  v4_cidr_blocks = ["10.1.0.0/24"]
}
`

func testAccMDBPGClusterConfigMain(name, desc, environment, version string, diskSize int32, deletionProtection bool) string {
	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "%s"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  labels = {
    test_key = "test_value"
  }

  maintenance_window {
    type = "WEEKLY"
    day  = "SAT"
    hour = 12
  }

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = %d
      disk_type_id       = "network-ssd"
    }
    access {
      web_sql       = true
      serverless    = true
      data_lens     = true
	  data_transfer = true
	  yandex_query  = true
    }
  }

  user {
    name     = "alice"
    password = "mysecurepassword"

    permission {
      database_name = "testdb"
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  database {
    owner      = "alice"
    name       = "testdb"
    lc_collate = "en_US.UTF-8"
    lc_type    = "en_US.UTF-8"
  }

  security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id]
  deletion_protection = %t
}
`, name, desc, environment, version, diskSize, deletionProtection)
}

func testAccMDBPGClusterDiskEncrypted(name, desc, environment, version string, diskSize int32) string {
	return fmt.Sprintf(pgVPCDependencies+kmsfixtures.DiskEncryptionKeyResource+`
resource "yandex_mdb_postgresql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "%s"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  labels = {
    test_key = "test_value"
  }

  maintenance_window {
    type = "WEEKLY"
    day  = "SAT"
    hour = 12
  }

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = %d
      disk_type_id       = "network-ssd"
    }
    access {
      web_sql       = true
      serverless    = true
      data_lens     = true
	  data_transfer = true
	  yandex_query  = true
    }
  }

  user {
    name     = "alice"
    password = "mysecurepassword"

    permission {
      database_name = "testdb"
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  database {
    owner      = "alice"
    name       = "testdb"
    lc_collate = "en_US.UTF-8"
    lc_type    = "en_US.UTF-8"
  }

  security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id]
  deletion_protection = false
  disk_encryption_key_id = "${yandex_kms_symmetric_key.disk_encrypt.id}"
}
`, name, desc, environment, version, diskSize)
}

func testAccMDBPGClusterConfigUpdated(name, desc, version string, diskSize int32, isPerfdiagEnable, isManagedRepackEnable bool) string {
	isPerfdiagAdvancedMode := isPerfdiagEnable && !strings.HasSuffix(version, "-1c")

	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  labels = {
    new_key = "new_value"
  }

  maintenance_window {
    type = "WEEKLY"
    day  = "WED"
    hour = 22
  }

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = %d
      disk_type_id       = "network-ssd"
    }
    access {
      web_sql       = true
      serverless    = false
      data_lens     = false
	  data_transfer = false
	  yandex_query  = false
    }
    performance_diagnostics {
	  enabled                      = %t
	  advanced_mode                = %t
      sessions_sampling_interval   = 9
      statements_sampling_interval = 60
    }

    disk_size_autoscaling {
      disk_size_limit           = 40
      planned_usage_threshold   = 70
      emergency_usage_threshold = 90
    }

    managed_repack {
      enabled = %t
    }

    backup_retain_period_days = 12
    
    pooler_config {
      pooling_mode        = "TRANSACTION"
      pooler_pool_discard = "false"
    }

    postgresql_config = {
      max_connections                   = 395
      enable_parallel_hash              = true
      autovacuum_vacuum_scale_factor    = 0.34
      default_transaction_isolation     = "TRANSACTION_ISOLATION_READ_UNCOMMITTED"
	  shared_preload_libraries          = "SHARED_PRELOAD_LIBRARIES_AUTO_EXPLAIN,SHARED_PRELOAD_LIBRARIES_PG_HINT_PLAN"
	  synchronous_commit        		= "SYNCHRONOUS_COMMIT_REMOTE_APPLY"
    }
  }

  user {
    name       = "alice"
    password   = "mysecurepassword"
    conn_limit = 42

    permission {
      database_name = "testdb"
    }

    permission {
      database_name = "newdb"
    }

    settings = {
      default_transaction_isolation = "read uncommitted"
      log_min_duration_statement    = 5000
    }
  }

  user {
    name     = "bob"
    password = "anothersecurepassword"

    permission {
      database_name = "newdb"
    }

    permission {
      database_name = "fornewuserdb"
    }

    settings = {
      default_transaction_isolation = "read committed"
      log_min_duration_statement    = 5000
    }
  }

  host {
    zone             = "ru-central1-d"
    subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
    assign_public_ip = true
  }

  database {
    owner      = "alice"
    name       = "testdb"
    lc_collate = "en_US.UTF-8"
    lc_type    = "en_US.UTF-8"
  }

  database {
    owner = "alice"
    name  = "newdb"
  }

  database {
    owner = "bob"
    name  = "fornewuserdb"
  }

  security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id, yandex_vpc_security_group.mdb-pg-test-sg-y.id]
}
`, name, desc, version, diskSize, isPerfdiagEnable, isPerfdiagAdvancedMode, isManagedRepackEnable)
}

func testAccMDBPGClusterConfigUpdated_removePoolerConfig(name, desc, version string, diskSize int32) string {

	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  labels = {
    new_key = "new_value"
  }

  maintenance_window {
    type = "WEEKLY"
    day  = "WED"
    hour = 22
  }

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = %d
      disk_type_id       = "network-ssd"
    }
    access {
      web_sql       = true
      serverless    = false
      data_lens     = false
	  data_transfer = false
	  yandex_query  = false
    }
    performance_diagnostics {
	  enabled                      = true
      sessions_sampling_interval   = 9
      statements_sampling_interval = 60
    }

    disk_size_autoscaling {
      disk_size_limit           = 40
      planned_usage_threshold   = 70
      emergency_usage_threshold = 90
    }
    
    backup_retain_period_days = 12

    postgresql_config = {
      max_connections                   = 395
      enable_parallel_hash              = true
      autovacuum_vacuum_scale_factor    = 0.34
      default_transaction_isolation     = "TRANSACTION_ISOLATION_READ_UNCOMMITTED"
	  shared_preload_libraries          = "SHARED_PRELOAD_LIBRARIES_AUTO_EXPLAIN,SHARED_PRELOAD_LIBRARIES_PG_HINT_PLAN"
	  synchronous_commit        		= "SYNCHRONOUS_COMMIT_REMOTE_APPLY"
    }
  }

  user {
    name       = "alice"
    password   = "mysecurepassword"
    conn_limit = 42

    permission {
      database_name = "testdb"
    }

    permission {
      database_name = "newdb"
    }

    settings = {
      default_transaction_isolation = "read uncommitted"
      log_min_duration_statement    = 5000
    }
  }

  user {
    name     = "bob"
    password = "anothersecurepassword"

    permission {
      database_name = "newdb"
    }

    permission {
      database_name = "fornewuserdb"
    }

    settings = {
      default_transaction_isolation = "read committed"
      log_min_duration_statement    = 5000
    }
  }

  host {
    zone             = "ru-central1-d"
    subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
    assign_public_ip = true
  }

  database {
    owner      = "alice"
    name       = "testdb"
    lc_collate = "en_US.UTF-8"
    lc_type    = "en_US.UTF-8"
  }

  database {
    owner = "alice"
    name  = "newdb"
  }

  database {
    owner = "bob"
    name  = "fornewuserdb"
  }

  security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id, yandex_vpc_security_group.mdb-pg-test-sg-y.id]
}
`, name, desc, version, diskSize)
}

func testAccMDBPGClusterConfigDropDatabaseAndChangeOwner(name, desc, version string, diskSize int32) string {

	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  labels = {
    new_key = "new_value"
  }

  maintenance_window {
    type = "WEEKLY"
    day  = "WED"
    hour = 22
  }

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = %d
      disk_type_id       = "network-ssd"
    }
    access {
      web_sql       = true
      serverless    = false
      data_lens     = false
	  data_transfer = false
	  yandex_query  = false
    }
    performance_diagnostics {
	  enabled                      = true
      sessions_sampling_interval   = 9
      statements_sampling_interval = 60
    }

    disk_size_autoscaling {
      disk_size_limit           = 40
      planned_usage_threshold   = 70
      emergency_usage_threshold = 90
    }

    backup_retain_period_days = 12

    postgresql_config = {
      max_connections                   = 395
      enable_parallel_hash              = true
      autovacuum_vacuum_scale_factor    = 0.34
      default_transaction_isolation     = "TRANSACTION_ISOLATION_READ_UNCOMMITTED"
	  shared_preload_libraries          = "SHARED_PRELOAD_LIBRARIES_AUTO_EXPLAIN,SHARED_PRELOAD_LIBRARIES_PG_HINT_PLAN"
	  synchronous_commit        		= "SYNCHRONOUS_COMMIT_REMOTE_APPLY"
    }
  }

  user {
    name       = "alice"
    password   = "mysecurepassword"
    conn_limit = 42

    permission {
      database_name = "testdb"
    }

    permission {
      database_name = "fornewuserdb"
    }

    settings = {
      default_transaction_isolation = "read uncommitted"
      log_min_duration_statement    = 5000
    }
  }

  user {
    name     = "bob"
    password = "anothersecurepassword"

    settings = {
      default_transaction_isolation = "read committed"
      log_min_duration_statement    = 5000
    }
  }

  host {
    zone             = "ru-central1-d"
    subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
    assign_public_ip = true
  }

  database {
    owner      = "alice"
    name       = "testdb"
    lc_collate = "en_US.UTF-8"
    lc_type    = "en_US.UTF-8"
  }

  database {
    owner = "alice"
    name  = "fornewuserdb"
  }

  security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id, yandex_vpc_security_group.mdb-pg-test-sg-y.id]
}
`, name, desc, version, diskSize)
}

func testAccMDBPGClusterConfigCheckUsersAndDBsDropping(name, desc, version string, diskSize int32) string {
	return fmt.Sprintf(pgVPCDependencies+`
	resource "yandex_mdb_postgresql_cluster" "foo" {
		name        = "%s"
		description = "%s"
		environment = "PRESTABLE"
		network_id  = yandex_vpc_network.mdb-pg-test-net.id
	  
		labels = {
		  new_key = "new_value"
		}
	  
		maintenance_window {
		  type = "WEEKLY"
		  day  = "WED"
		  hour = 22
		}
	  
		config {
			version = "%s"
	  
			resources {
				resource_preset_id = "s2.micro"
				disk_size          = %d
				disk_type_id       = "network-ssd"
			}

			access {
				web_sql       = true
				serverless    = false
				data_lens     = false
				data_transfer = false
				yandex_query  = false
			}
			performance_diagnostics {
			    enabled                      = true
				sessions_sampling_interval   = 9
				statements_sampling_interval = 60
			}

			disk_size_autoscaling {
				disk_size_limit		        = 40
				planned_usage_threshold 	= 70
				emergency_usage_threshold	= 90
			}
			
			backup_retain_period_days = 12
		
			postgresql_config = {
				max_connections                   = 395
				enable_parallel_hash              = true
				autovacuum_vacuum_scale_factor    = 0.34
				default_transaction_isolation     = "TRANSACTION_ISOLATION_READ_UNCOMMITTED"
				shared_preload_libraries          = "SHARED_PRELOAD_LIBRARIES_AUTO_EXPLAIN,SHARED_PRELOAD_LIBRARIES_PG_HINT_PLAN"
				synchronous_commit        		  = "SYNCHRONOUS_COMMIT_REMOTE_APPLY"
			}
		}
	  
		user {
		  name       = "alice"
		  password   = "mysecurepassword"
		  conn_limit = 42
	  
		  permission {
			database_name = "testdb"
		  }
	  
		  settings = {
			default_transaction_isolation = "read uncommitted"
			log_min_duration_statement    = 5000
		  }
		}
	  
		host {
		  zone             = "ru-central1-d"
		  subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
		}
	  
		database {
		  owner      = "alice"
		  name       = "testdb"
		  lc_collate = "en_US.UTF-8"
		  lc_type    = "en_US.UTF-8"
		}
	  
		security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id, yandex_vpc_security_group.mdb-pg-test-sg-y.id]
	  }
`, name, desc, version, diskSize)
}

func testAccMDBPGClusterConfigHABasicConfig(name, hosts, version, clientTLSMode string) string {
	clientTLSModeConfig := ""
	if clientTLSMode != "" {
		clientTLSModeConfig = fmt.Sprintf("client_tls_mode = %q", clientTLSMode)
	}
	return fmt.Sprintf(pgVPCDependenciesMultiZone+`
resource "yandex_mdb_postgresql_cluster" "ha_cluster" {
  name        = "%s"
  description = "PostgreSQL HA Cluster without names Terraform Test"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  config {
    %s
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = 18
      disk_type_id       = "network-ssd"
    }

    pooler_config {
      pooling_mode        = "TRANSACTION"
      pooler_pool_discard = "false"
    }
  }

  %s
}
`, name, clientTLSModeConfig, version, hosts)
}

// Unnamed hosts sharing a zone and subnet need identical options because refresh matches only those fields.
func testAccMDBPGClusterConfigHA(name, version, clientTLSMode string) string {
	return testAccMDBPGClusterConfigHABasicConfig(name, `
	host {
		zone             = "ru-central1-a"
		subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
	}
	host {
		zone             = "ru-central1-d"
		subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
		assign_public_ip = true
	}
	host {
		zone             = "ru-central1-d"
		subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
		assign_public_ip = true
	}

	maintenance_window {
		type = "ANYTIME"
  	}
`, version, clientTLSMode)
}

func testAccMDBPGClusterConfigHAChangePublicIP(name, version string) string {
	return testAccMDBPGClusterConfigHABasicConfig(name, `
	host {
		zone             = "ru-central1-a"
		subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
		assign_public_ip = true
	}
	host {
		zone             = "ru-central1-d"
		subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
	}
	host {
		zone             = "ru-central1-d"
		subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
	}

	maintenance_window {
		type = "ANYTIME"
  	}
`, version, "")
}

func testAccMDBPGClusterConfigHANamedBasicConfig(name, hosts, version string) string {
	return testAccMDBPGClusterConfigHANamedWithDescription(name, version, "PostgreSQL HA Cluster Terraform Test", hosts, "")
}

func testAccMDBPGClusterConfigHANamedWithDescription(name, version, description, hosts, clientTLSMode string) string {
	clientTLSModeConfig := ""
	if clientTLSMode != "" {
		clientTLSModeConfig = fmt.Sprintf("client_tls_mode = %q", clientTLSMode)
	}
	return fmt.Sprintf(pgVPCDependenciesMultiZone+`
resource "yandex_mdb_postgresql_cluster" "ha_cluster_with_names" {
  name        = "%s"
  description = %q
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  labels = {
    new_key = "new_value"
  }

  config {
    %s
    version = "%s"

    resources {
      resource_preset_id = "s2.small"
      disk_size          = 18
      disk_type_id       = "network-ssd"
    }

    pooler_config {
      pooling_mode        = "TRANSACTION"
      pooler_pool_discard = "false"
    }
  }

%s
}
`, name, description, clientTLSModeConfig, version, hosts)
}

func testAccMDBPGClusterConfigHANamedSwitchMaster(name, version, master, description, clientTLSMode string) string {
	return testAccMDBPGClusterConfigHANamedWithDescription(name, version, description, fmt.Sprintf(`
  host_master_name = %q

  host {
    name      = "na"
    zone      = "ru-central1-a"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
    
    assign_public_ip = true
  }

  host {
    name      = "nd"
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  host {
    name      = "nb"
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  host {
    name      = "nc"
    zone      = "ru-central1-a"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
  }
`, master), clientTLSMode)
}

func testAccMDBPGClusterConfigHANamedChangePublicIP(name, version string) string {
	return testAccMDBPGClusterConfigHANamedBasicConfig(name, `
  host {
    name                    = "na"
    zone                    = "ru-central1-a"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
  }

  host {
    name                    = "nd"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  host {
    name                    = "nb"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  host {
    name             = "nc"
    zone             = "ru-central1-a"
    subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
    
    assign_public_ip = true
  }
`, version)
}

func testAccMDBPGClusterConfigHANamedWithCascade(name, version string) string {
	return testAccMDBPGClusterConfigHANamedBasicConfig(name, `
  host {
    name                    = "na"
    zone                    = "ru-central1-a"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
  }

  host {
    name                    = "nd"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  host {
    name                    = "nb"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
    
    replication_source_name = "na"
  }

  host {
    name             = "nc"
    zone             = "ru-central1-a"
    subnet_id        = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
    assign_public_ip = true

    replication_source_name = "nb"
  }
`, version)
}

func testAccMDBPGClusterConfigHANamedDeleteLastHost(name, version string) string {
	return testAccMDBPGClusterConfigHANamedBasicConfig(name, `
  host {
    name                    = "na"
    zone                    = "ru-central1-a"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-a.id
  }

  host {
    name                    = "nd"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  host {
    name                    = "nb"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }
`, version)
}

func testAccMDBPGClusterConfigHANamedDeleteFirstHost(name, version string) string {
	return testAccMDBPGClusterConfigHANamedBasicConfig(name, `
  host {
    name                    = "nd"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }

  host {
    name                    = "nb"
    zone                    = "ru-central1-d"
    subnet_id               = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }
`, version)
}

func testAccMDBPGClusterConfigRestore(clusterName string, deletionProtection bool) string {
	return fmt.Sprintf(pgVPCDependencies+`	  
	resource "yandex_mdb_postgresql_cluster" "foo" {
		name        = "%s"
		description = "PostgreSQL Cluster Restore Test"
		environment = "PRODUCTION"
		network_id  = yandex_vpc_network.mdb-pg-test-net.id
		folder_id = "%s"

		restore {
			backup_id = "%s"
		}
	  
		labels = {
		  test_key = "test_value"
		}

		maintenance_window {
			type = "WEEKLY"
			day  = "SAT"
			hour = 12
		}
	  
		config {
		  version = "%s"
	  
		  resources {
			resource_preset_id = "s2.micro"
			disk_size          = 10
			disk_type_id       = "network-ssd"
		  }
		  access {
			web_sql       = true
			serverless    = true
			data_lens     = true
			data_transfer = true
			yandex_query  = true
		  }
		}
	  
		host {
		  zone      = "ru-central1-d"
		  subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
		}
	  
		security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id]
		deletion_protection = %t
	  }
`, clusterName, acceptance.FolderID(), pgRestoreBackupId, postgresqlRestoreVersion, deletionProtection)
}

func testAccMDBPGClusterConfigRestoreWithEncryption(clusterName string, backupId, diskEncryptionKeyId string) string {
	return fmt.Sprintf(pgVPCDependencies+`	  
	resource "yandex_mdb_postgresql_cluster" "foo" {
		name        = "%s"
		description = "PostgreSQL Cluster Restore Test"
		environment = "PRODUCTION"
		network_id  = yandex_vpc_network.mdb-pg-test-net.id
		folder_id = "%s"

		restore {
			backup_id = "%s"
		}
	  
		labels = {
		  test_key = "test_value"
		}

		maintenance_window {
			type = "WEEKLY"
			day  = "SAT"
			hour = 12
		}
	  
		config {
		  version = "%s"
	  
		  resources {
			resource_preset_id = "s2.micro"
			disk_size          = 10
			disk_type_id       = "network-ssd"
		  }
		  access {
			web_sql       = true
			serverless    = true
			data_lens     = true
			data_transfer = true
		  }
		}
	  
		host {
		  zone      = "ru-central1-d"
		  subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
		}
	  
		security_group_ids = [yandex_vpc_security_group.mdb-pg-test-sg-x.id]
		deletion_protection = false
		disk_encryption_key_id = "%s"
	  }
`, clusterName, acceptance.FolderID(), backupId, postgresqlRestoreVersion, diskEncryptionKeyId)
}

func testAccMDBPGClusterConfigRestoreDropEncryption(clusterName string) string {
	return testAccMDBPGClusterConfigRestoreWithEncryption(clusterName, pgRestoreBackupIdEncrypted, "")
}

func testAccMDBPGClusterConfigRestoreAddEncryption(clusterName string) string {
	return kmsfixtures.DiskEncryptionKeyResource + testAccMDBPGClusterConfigRestoreWithEncryption(
		clusterName, pgRestoreBackupId, "${yandex_kms_symmetric_key.disk_encrypt.id}")
}

func TestAccMDBPostgreSQLCluster_priority(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var cluster postgresql.Cluster
	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	clusterName := acctest.RandomWithPrefix("tf-postgresql-priority")
	clusterResource := "yandex_mdb_postgresql_cluster.test_priority"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBPGClusterDestroy,
		Steps: []resource.TestStep{
			// Check host priority
			{
				Config: testAccMDBPGClusterConfigWithPriority(clusterName, version, 10),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "host.0.name", "host-a"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.priority", "10"),
				),
			},
			mdbPGClusterImportStep(clusterResource),
			// Omitting priority from config must keep the previously set value (no reset to 0)
			{
				Config: testAccMDBPGClusterConfigPriorityOmitted(clusterName, version),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "host.0.priority", "10"),
				),
			},
			// Host priority without name -> error
			{
				Config:      testAccMDBPGClusterConfigPriorityWithoutName(clusterName, version),
				ExpectError: regexp.MustCompile(".*priority can be set only when name is specified.*"),
			},
		},
	})
}

func testAccMDBPGClusterConfigWithPriority(name, version string, priority int) string {
	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "test_priority" {
  name        = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = 10
      disk_type_id       = "network-ssd"
    }
  }

  host {
    name      = "host-a"
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
    priority  = %d
  }
}
`, name, version, priority)
}

func testAccMDBPGClusterConfigPriorityOmitted(name, version string) string {
	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "test_priority" {
  name        = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = 10
      disk_type_id       = "network-ssd"
    }
  }

  host {
    name      = "host-a"
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }
}
`, name, version)
}

func testAccMDBPGClusterConfigPriorityWithoutName(name, version string) string {
	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "test_priority" {
  name        = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = 10
      disk_type_id       = "network-ssd"
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
    priority  = 10
  }
}
`, name, version)
}

func TestAccMDBPostgreSQLCluster_connectionManager(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var cluster postgresql.Cluster
	version := postgresql_versions[rand.Intn(len(postgresql_versions))]
	clusterName := acctest.RandomWithPrefix("tf-postgresql-cm")
	clusterResource := "yandex_mdb_postgresql_cluster.test_connection_manager"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBPGClusterDestroy,
		Steps: []resource.TestStep{
			// Create with connection_manager enabled
			{
				Config: testAccMDBPGClusterConfigWithConnectionManager(clusterName, version, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(clusterResource, &cluster, 1),
					resource.TestCheckResourceAttr(clusterResource, "config.0.connection_manager.0.enabled", "true"),
				),
			},
			// Re-plan with the same config: no drift expected on computed folder IDs.
			{
				Config:             testAccMDBPGClusterConfigWithConnectionManager(clusterName, version, true),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			mdbPGClusterImportStep(clusterResource),
			// Error on trying to set enabled = false
			{
				Config:      testAccMDBPGClusterConfigWithConnectionManager(clusterName, version, false),
				ExpectError: regexp.MustCompile(".*enabled cannot be set to false.*"),
			},
		},
	})
}

func testAccMDBPGClusterConfigWithConnectionManager(name, version string, enabled bool) string {
	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "test_connection_manager" {
  name        = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mdb-pg-test-net.id

  config {
    version = "%s"

    resources {
      resource_preset_id = "s2.micro"
      disk_size          = 10
      disk_type_id       = "network-ssd"
    }

    connection_manager {
      enabled = %t
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
  }
}
`, name, version, enabled)
}

package acceptance

import (
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	mdbsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/sdkcommon"

	kmssdk "github.com/yandex-cloud/go-sdk/v2/services/kms/v1"

	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"testing"
	"time"

	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	sweep "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sweep"

	kmsfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/kms/testfixtures"

	testconfig "github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/mysql/v1"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/vpc/v1"

	mysqlsdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/mysql/v1"

	vpcsdk "github.com/yandex-cloud/go-sdk/v2/services/vpc/v1"

	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"

	svc_mysql "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/mysql/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	mysqlResourceType          = "yandex_mdb_mysql_cluster"
	mysqlResourceFoo           = mysqlResourceType + ".foo"
	msRestoreBackupId          = "c9qnlqr37bgp53r9pbek:mdbel77v1so5qiu199ua"
	msRestoreSourceClusterId   = "c9qnlqr37bgp53r9pbek"
	msRestoreBackupIdEncrypted = "c9qpn7idf2pvl1077h8j:mdbq3r80r4hbj8uu26sd"
)

func mdbMysqlClusterImportStep(name string) resource.TestStep {
	return resource.TestStep{
		ResourceName:      name,
		ImportState:       true,
		ImportStateVerify: true,
		ImportStateVerifyIgnore: []string{
			"database",                       // not returned
			"user",                           // not returned
			"health",                         // volatile value
			"host",                           // the order of hosts differs
			"allow_regeneration_host",        // Only state flag
			"host.0.name",                    // not returned
			"host.1.name",                    // not returned
			"host.2.name",                    // not returned
			"host.0.replication_source_name", // not returned
			"host.1.replication_source_name", // not returned
			"host.2.replication_source_name", // not returned
		},
	}
}

type MockPermission struct {
	DatabaseName string
	Roles        []string
}

// Test that a MySQL Cluster can be created, updated and destroyed
func TestAccMDBMySQLCluster_full(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var cluster mysql.Cluster
	mysqlName := acctest.RandomWithPrefix("tf-mysql")
	mysqlDesc := "MySQL Cluster Terraform Test"
	mysqlDesc2 := "MySQL Cluster Terraform Test Updated"
	folderID := acceptance.FolderID()
	var hostNames *[]string = new([]string)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBMysqlClusterDestroy,
		Steps: []resource.TestStep{
			// Create MySQL Cluster
			{
				Config: testAccMDBMySQLClusterConfigMain(mysqlName, mysqlDesc, "PRESTABLE", true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "description", mysqlDesc),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "host.0.fqdn"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.assign_public_ip", "false"),
					suite.testAccCheckMDBMySQLClusterHasDatabases(mysqlResourceFoo, []string{"testdb"}),
					suite.testAccCheckMDBMysqlClusterHasUsers(mysqlResourceFoo, map[string][]MockPermission{
						"john": {MockPermission{"testdb", []string{"ALL", "INSERT"}}},
					}),
					testAccCheckMDBMysqlClusterHasResources(&cluster, "s2.micro", "network-ssd", 17179869184),
					testAccCheckMDBMysqlClusterHasBackupWindow(&cluster, 3, 22),
					testAccCheckMDBMysqlClusterContainsLabel(&cluster, "test_key", "test_value"),
					statecheck.CheckCreatedAtAttr(mysqlResourceFoo),
					suite.testAccCheckMDBMysqlClusterHasHosts(mysqlResourceFoo, 1),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "deletion_protection", "true"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.day", "SAT"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.hour", "12"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "mysql_config.sql_mode", "ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "mysql_config.innodb_print_all_deadlocks", "true"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "backup_retain_period_days", "12"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "disk_size_autoscaling.0.disk_size_limit", "0"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "disk_size_autoscaling.0.planned_usage_threshold", "0"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "disk_size_autoscaling.0.emergency_usage_threshold", "0"),
					suite.testAccCheckMDBMysqlClusterSettingsDiskSizeAutoscaling(mysqlResourceFoo, 0, 0, 0),

					suite.testAccCheckMDBMysqlClusterSettingsPerformanceDiagnostics(mysqlResourceFoo, true, 300, 400),
					suite.testAccMDBMysqlGetHostNames(mysqlResourceFoo, hostNames),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// uncheck 'deletion_protection'
			{
				Config: testAccMDBMySQLClusterConfigMain(mysqlName, mysqlDesc, "PRESTABLE", false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "deletion_protection", "false"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// check 'deletion_protection'
			{
				Config: testAccMDBMySQLClusterConfigMain(mysqlName, mysqlDesc, "PRESTABLE", true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "deletion_protection", "true"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// trigger deletion by changing environment
			{
				Config:      testAccMDBMySQLClusterConfigMain(mysqlName, mysqlDesc, "PRODUCTION", true),
				ExpectError: regexp.MustCompile(".*The operation was rejected because cluster has 'deletion_protection' = ON.*"),
			},
			// uncheck 'deletion_protection'
			{
				Config: testAccMDBMySQLClusterConfigMain(mysqlName, mysqlDesc, "PRESTABLE", false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "deletion_protection", "false"),
				),
			},
			// Change some options
			{
				Config: testAccMDBMySQLClusterVersionUpdate(mysqlName, mysqlDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "version", "8.0"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// Change some options
			{
				Config: testAccMDBMySQLClusterConfigUpdated(mysqlName, mysqlDesc2),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "description", mysqlDesc2),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "host.0.fqdn"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.assign_public_ip", "true"),
					suite.testAccCheckMDBMySQLClusterHasDatabases(mysqlResourceFoo, []string{"testdb", "new_testdb"}),
					suite.testAccCheckMDBMysqlClusterHasUsers(mysqlResourceFoo, map[string][]MockPermission{
						"john": {MockPermission{"testdb", []string{"ALL", "DROP", "DELETE"}}},
						"mary": {MockPermission{"testdb", []string{"ALL", "INSERT"}}, MockPermission{"new_testdb", []string{"ALL", "INSERT"}}},
					}),
					testAccCheckMDBMysqlClusterHasResources(&cluster, "s2.micro", "network-ssd", 25769803776),
					testAccCheckMDBMysqlClusterHasBackupWindow(&cluster, 5, 44),
					testAccCheckMDBMysqlClusterContainsLabel(&cluster, "new_key", "new_value"),
					statecheck.CheckCreatedAtAttr(mysqlResourceFoo),
					suite.testAccCheckMDBMysqlClusterHasHosts(mysqlResourceFoo, 1),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "security_group_ids.#", "2"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "user.0.connection_limits.0.max_questions_per_hour", "10"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "user.0.global_permissions.#", "2"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "user.0.authentication_plugin", "SHA256_PASSWORD"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "access.0.web_sql", "true"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "access.0.data_lens", "true"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "access.0.data_transfer", "true"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "access.0.yandex_query", "true"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "mysql_config.sql_mode", "IGNORE_SPACE,NO_ENGINE_SUBSTITUTION,NO_ZERO_DATE,HIGH_NOT_PRECEDENCE"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "mysql_config.max_connections", "10"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "mysql_config.default_authentication_plugin", "MYSQL_NATIVE_PASSWORD"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "mysql_config.innodb_print_all_deadlocks", "true"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.day", "WED"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.hour", "22"),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "disk_size_autoscaling.0.disk_size_limit", "40"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "disk_size_autoscaling.0.planned_usage_threshold", "70"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "disk_size_autoscaling.0.emergency_usage_threshold", "90"),
					suite.testAccCheckMDBMysqlClusterSettingsDiskSizeAutoscaling(mysqlResourceFoo, 40, 70, 90),

					resource.TestCheckResourceAttr(mysqlResourceFoo, "backup_retain_period_days", "13"),
					suite.testAccMDBMysqlCompareHostNames(mysqlResourceFoo, hostNames),
				),
			},
		},
	},
	)
}

func TestAccMDBMySQLCluster_connectionManager(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var cluster mysql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-mysql-cm")
	clusterResource := "yandex_mdb_mysql_cluster.test_connection_manager"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBMysqlClusterDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccMDBMySQLClusterConfigWithConnectionManager(clusterName, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(clusterResource, &cluster),
					resource.TestCheckResourceAttr(clusterResource, "connection_manager.0.enabled", "true"),
				),
			},
			// Re-plan with the same config: no drift expected on computed folder IDs.
			{
				Config:             testAccMDBMySQLClusterConfigWithConnectionManager(clusterName, true),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			mdbMysqlClusterImportStep(clusterResource),
			{
				Config:      testAccMDBMySQLClusterConfigWithConnectionManager(clusterName, false),
				ExpectError: regexp.MustCompile(".*enabled cannot be set to false.*"),
			},
		},
	})
}

func TestAccMDBMySQLClusterHA_update(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var cluster mysql.Cluster
	mysqlName := acctest.RandomWithPrefix("tf-mysql")
	var hostNames *[]string = new([]string)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBMysqlClusterDestroy,
		Steps: []resource.TestStep{
			// Add new host
			{
				Config: testAccMDBMysqlClusterHA(mysqlName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),

					suite.testAccCheckMDBMysqlClusterHasHosts(mysqlResourceFoo, 3),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "host.0.fqdn"),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "host.1.fqdn"),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "host.2.fqdn"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.1.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.2.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.type", "ANYTIME"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// Add new host 2 cc
			{
				Config: testAccMDBMysqlClusterHA2(mysqlName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),

					suite.testAccCheckMDBMysqlClusterHasHosts(mysqlResourceFoo, 4),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.zone", "ru-central1-d"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.1.zone", "ru-central1-a"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.2.zone", "ru-central1-d"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.3.zone", "ru-central1-d"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.1.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.2.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.3.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.type", "ANYTIME"),
					suite.testAccMDBMysqlGetHostNames(mysqlResourceFoo, hostNames),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// Configure cascade replica
			{
				Config: testAccMDBMysqlClusterHANamedWithCascade(mysqlName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "host.0.replication_source"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.replication_source_name", "nb"),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "host.1.replication_source"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.1.replication_source_name", "na"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.type", "ANYTIME"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// Change public IP for 2 hosts
			{
				Config: testAccMDBMysqlClusterHANamedChangePublicIP(mysqlName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.1.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.2.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.3.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.type", "ANYTIME"),
					suite.testAccMDBMysqlCompareHostNames(mysqlResourceFoo, hostNames),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// Change backup priority for 2 hosts
			{
				Config: testAccMDBMysqlClusterWithBackupPriorities(mysqlName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.backup_priority", "10"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.1.backup_priority", "5"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.type", "ANYTIME"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
			// Change host priority for 2 hosts
			{
				Config: testAccMDBMysqlClusterWithPriorities(mysqlName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "name", mysqlName),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.0.priority", "10"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "host.1.priority", "5"),
					resource.TestCheckResourceAttr(mysqlResourceFoo, "maintenance_window.0.type", "ANYTIME"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
		},
	},
	)
}

// Test that MySQL cluster can be restored
func TestAccMDBMySQLCluster_restore(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	restoreVariables := testconfig.Variables{}

	var cluster mysql.Cluster
	const clusterResourceName = "restore_test"
	clusterResource := "yandex_mdb_mysql_cluster." + clusterResourceName
	clusterName := acctest.RandomWithPrefix("mysql-restored-cluster")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             resource.ComposeTestCheckFunc(suite.testAccCheckMDBMysqlClusterDestroy),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					backup := latestMySQLBackup(t, msRestoreSourceClusterId)
					restoreVariables["name"] = testconfig.StringVariable(clusterName)
					restoreVariables["deletion_protection"] = testconfig.BoolVariable(true)
					restoreVariables["backup_id"] = testconfig.StringVariable(backup.GetId())
					restoreVariables["restore_time"] = testconfig.StringVariable(resolvePITRTime(backup.GetCreatedAt().AsTime()))
				},
				Config:          testAccMDBMySQLClusterConfigRestore(clusterResourceName),
				ConfigVariables: restoreVariables,
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(clusterResource, &cluster),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "description", "MySQL Cluster Restore Test"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.zone", "ru-central1-d"),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "true"),
					testAccCheckMDBMysqlClusterHasResources(&cluster, "s2.micro", "network-ssd", 10737418240),
					resource.TestCheckNoResourceAttr(clusterResource, "disk_encryption_key_id"),
				),
			},
			// Uncheck deletion_protection
			{
				PreConfig: func() {
					restoreVariables["deletion_protection"] = testconfig.BoolVariable(false)
				},
				Config:          testAccMDBMySQLClusterConfigRestore(clusterResourceName),
				ConfigVariables: restoreVariables,
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(clusterResource, &cluster),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "false"),
				),
			},
		},
	})
}

// Test that MySQL cluster can be restored from source cluster
func TestAccMDBMySQLCluster_restoreFromSourceCluster(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	restoreVariables := testconfig.Variables{}

	var cluster mysql.Cluster
	const clusterResourceName = "restore_from_source_cluster_test"
	clusterResource := "yandex_mdb_mysql_cluster." + clusterResourceName
	clusterName := acctest.RandomWithPrefix("mysql-restored-from-source-cluster-cluster")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             resource.ComposeTestCheckFunc(suite.testAccCheckMDBMysqlClusterDestroy),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					backup := latestMySQLBackup(t, msRestoreSourceClusterId)
					restoreVariables["name"] = testconfig.StringVariable(clusterName)
					restoreVariables["source_cluster_id"] = testconfig.StringVariable(msRestoreSourceClusterId)
					restoreVariables["restore_time"] = testconfig.StringVariable(resolvePITRTime(backup.GetCreatedAt().AsTime()))
				},
				Config:          testAccMDBMySQLClusterConfigRestore(clusterResourceName),
				ConfigVariables: restoreVariables,
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(clusterResource, &cluster),
					resource.TestCheckResourceAttr(clusterResource, "name", clusterName),
					resource.TestCheckResourceAttr(clusterResource, "description", "MySQL Cluster Restore Test"),
					resource.TestCheckResourceAttr(clusterResource, "host.0.zone", "ru-central1-d"),
					resource.TestCheckResourceAttr(clusterResource, "deletion_protection", "false"),
					testAccCheckMDBMysqlClusterHasResources(&cluster, "s2.micro", "network-ssd", 10737418240),
					resource.TestCheckNoResourceAttr(clusterResource, "disk_encryption_key_id"),
				),
			},
		},
	})
}

func TestAccMDBMySQLCluster_EncryptedDisk(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var cluster mysql.Cluster
	mysqlName := acctest.RandomWithPrefix("tf-mysql-disk-encryption")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBMysqlClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			// Create MySQL Cluster with disk encryption
			{
				Config: testAccMDBMySQLClusterDiskEncrypted(mysqlName, "Encrypted MySQL cluster"),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(mysqlResourceFoo, &cluster),
					resource.TestCheckResourceAttrSet(mysqlResourceFoo, "disk_encryption_key_id"),
				),
			},
			mdbMysqlClusterImportStep(mysqlResourceFoo),
		},
	})
}

// Test that encrypted MySQL Cluster can restore and remove encryption
func TestAccMDBMySQLCluster_dropDiskEncryption(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	restoreVariables := testconfig.Variables{}

	var cluster mysql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-mysql-drop-disk-encryption")
	const clusterResourceName = "restore_with_encryption_test"
	clusterResource := "yandex_mdb_mysql_cluster." + clusterResourceName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBMysqlClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					restoreVariables["name"] = testconfig.StringVariable(clusterName)
					restoreVariables["disk_size"] = testconfig.IntegerVariable(16)
					restoreVariables["backup_id"] = testconfig.StringVariable(msRestoreBackupIdEncrypted)
					restoreVariables["disk_encryption"] = testconfig.BoolVariable(false)
				},
				Config:          testAccMDBMySQLClusterConfigRestore(clusterResourceName),
				ConfigVariables: restoreVariables,
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(clusterResource, &cluster),
					resource.TestCheckNoResourceAttr(clusterResource, "disk_encryption_key_id"),
				),
			},
		},
	})
}

// Test that encrypted MySQL Cluster can be restored with encryption
func TestAccMDBMySQLCluster_addDiskEncryption(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	restoreVariables := testconfig.Variables{}

	var cluster mysql.Cluster
	clusterName := acctest.RandomWithPrefix("tf-mysql-add-disk-encryption")
	const clusterResourceName = "restore_with_encryption_test"
	clusterResource := "yandex_mdb_mysql_cluster." + clusterResourceName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBMysqlClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					restoreVariables["name"] = testconfig.StringVariable(clusterName)
					restoreVariables["disk_size"] = testconfig.IntegerVariable(16)
					restoreVariables["backup_id"] = testconfig.StringVariable(msRestoreBackupId)
					restoreVariables["disk_encryption"] = testconfig.BoolVariable(true)
				},
				Config:          testAccMDBMySQLClusterConfigRestore(clusterResourceName),
				ConfigVariables: restoreVariables,
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMySQLClusterExists(clusterResource, &cluster),
					resource.TestCheckResourceAttrSet(clusterResource, "disk_encryption_key_id"),
				),
			},
		},
	})
}

func latestMySQLBackup(t *testing.T, clusterID string) *mysql.Backup {
	t.Helper()

	config, err := sweep.ConfigForSweepers()
	if err != nil {
		t.Fatalf("creating MySQL client: %s", err)
	}
	ctx, cancel := config.ContextWithTimeout(time.Minute)
	defer cancel()

	it := mysqlsdk.NewClusterClient(config.SDK).BackupsIterator(ctx, &mysql.ListClusterBackupsRequest{
		ClusterId: clusterID,
		PageSize:  mdbsdkcommon.DefaultMDBPageSize,
	})
	var latest *mysql.Backup
	for it.Next() {
		backup := it.Value()
		if backup.GetStatus() != mysql.Backup_DONE || backup.GetType() != mysql.Backup_AUTOMATED || backup.GetCreatedAt() == nil {
			continue
		}
		if latest == nil || backup.GetCreatedAt().AsTime().After(latest.GetCreatedAt().AsTime()) {
			latest = backup
		}
	}
	if err := it.Error(); err != nil {
		t.Fatalf("listing MySQL backups for cluster %q: %s", clusterID, err)
	}
	if latest == nil {
		t.Fatalf("no completed automatic MySQL backup found for cluster %q", clusterID)
	}

	return latest
}

func resolvePITRTime(finishedAt time.Time) string {
	pitrTime := finishedAt.Add(5 * time.Minute)
	if now := time.Now().UTC(); pitrTime.After(now) {
		pitrTime = now
	}
	return pitrTime.UTC().Format("2006-01-02T15:04:05")
}

func (suite testSuite) testAccCheckMDBMysqlClusterDestroy(state *terraform.State) error {
	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return configErr
	}

	networkClient := vpcsdk.NewNetworkClient(config.SDK)

	for _, rs := range state.RootModule().Resources {
		if rs.Type != mysqlResourceType {
			continue
		}

		_, err := mysqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &mysql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})

		if err == nil {
			return fmt.Errorf("MySQL Cluster still exists")
		}
	}

	for _, rs := range state.RootModule().Resources {
		if rs.Type != "yandex_vpc_network" {
			continue
		}

		_, err := networkClient.Get(context.Background(), &vpc.GetNetworkRequest{
			NetworkId: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("Network still exists")
		}
	}

	return nil
}

func (suite testSuite) testAccCheckMDBMySQLClusterExists(resource string, cluster *mysql.Cluster) resource.TestCheckFunc {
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

		found, err := mysqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &mysql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("MySQL Cluster not found")
		}

		*cluster = *found

		return nil
	}
}

func (suite testSuite) testAccCheckMDBMySQLClusterHasDatabases(resource string, databases []string) resource.TestCheckFunc {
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

		resp, err := mysqlsdk.NewDatabaseClient(config.SDK).List(context.Background(), &mysql.ListDatabasesRequest{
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

func (suite testSuite) testAccCheckMDBMysqlClusterHasHosts(resource string, expectedHostCount int) resource.TestCheckFunc {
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

		resp, err := mysqlsdk.NewClusterClient(config.SDK).ListHosts(context.Background(), &mysql.ListClusterHostsRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}

		if len(resp.Hosts) != expectedHostCount {
			return fmt.Errorf("Expected %d hosts, found %d", expectedHostCount, len(resp.Hosts))
		}

		return nil
	}
}

func (suite testSuite) testAccCheckMDBMysqlClusterHasUsers(resource string, perms map[string][]MockPermission) resource.TestCheckFunc {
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

		resp, err := mysqlsdk.NewUserClient(config.SDK).List(context.Background(), &mysql.ListUsersRequest{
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

			databases := []string{}
			for _, permission := range u.Permissions {
				databases = append(databases, permission.DatabaseName)
				err = checkRoles(u.Name, permission, ps)
				if err != nil {
					return err
				}
			}

			expectedDatabases := []string{}
			for _, permission := range ps {
				expectedDatabases = append(expectedDatabases, permission.DatabaseName)
			}

			sort.Strings(expectedDatabases)
			sort.Strings(databases)
			if fmt.Sprintf("%v", expectedDatabases) != fmt.Sprintf("%v", databases) {
				return fmt.Errorf("User %s has wrong permissions, %v. Expected %v", u.Name, databases, expectedDatabases)
			}
		}

		return nil
	}
}

func checkRoles(name string, permission *mysql.Permission, expectedPermissions []MockPermission) error {
	for _, expectedPermission := range expectedPermissions {
		if permission.DatabaseName != expectedPermission.DatabaseName {
			continue
		}
		roles := permission.Roles
		expectedRoles, err := svc_mysql.BindDatabaseRoles(expectedPermission.Roles)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%v", roles) != fmt.Sprintf("%v", expectedRoles) {
			return fmt.Errorf("User %s has wrong permissions, wrong roles, %v. Expected %v", name, roles, expectedRoles)
		}
	}
	return nil
}

func testAccCheckMDBMysqlClusterHasBackupWindow(resource *mysql.Cluster, hours, minutes int32) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		window := resource.Config.BackupWindowStart
		if window == nil {
			return fmt.Errorf("Missing backup_window_start for '%s'", resource.Id)
		}
		if window.Hours != hours {
			return fmt.Errorf("Expected backup_window_start hours '%d', got '%d'", hours, window.Hours)
		}
		if window.Minutes != minutes {
			return fmt.Errorf("Expected backup_window_start minutes '%d', got '%d'", minutes, window.Minutes)
		}
		return nil
	}
}

func testAccCheckMDBMysqlClusterHasResources(resource *mysql.Cluster, resourcePresetID, diskTypeID string, diskSize int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := resource.Config.Resources
		if rs.ResourcePresetId != resourcePresetID {
			return fmt.Errorf("Expected resource preset id '%s', got '%s'", resourcePresetID, rs.ResourcePresetId)
		}
		if rs.DiskTypeId != diskTypeID {
			return fmt.Errorf("Expected disk type id '%d', got '%d'", diskSize, rs.DiskSize)
		}
		if rs.DiskSize != diskSize {
			return fmt.Errorf("Expected disk size '%d', got '%d'", diskSize, rs.DiskSize)
		}
		return nil
	}
}

func testAccCheckMDBMysqlClusterContainsLabel(resource *mysql.Cluster, key string, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		v, ok := resource.Labels[key]
		if !ok {
			return fmt.Errorf("Expected label with key '%s' not found", key)
		}
		if v != value {
			return fmt.Errorf("Incorrect label value for key '%s': expected '%s' but found '%s'", key, value, v)
		}
		return nil
	}
}

func (suite testSuite) testAccCheckMDBMysqlClusterSettingsPerformanceDiagnostics(r string, enabled bool, sessionSamplingInterval int, statementSamplingInterval int) resource.TestCheckFunc {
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

		found, err := mysqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &mysql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Config.PerformanceDiagnostics.Enabled != enabled {
			return fmt.Errorf("Cluster.Config.PerformanceDiagnostics.Enabled must be %t, current %v",
				enabled, found.Config.PerformanceDiagnostics.Enabled)
		}

		if found.Config.PerformanceDiagnostics.SessionsSamplingInterval != int64(sessionSamplingInterval) {
			return fmt.Errorf("Cluster.Config.PerformanceDiagnostics.SessionsSamplingInterval must be %d, current %v",
				sessionSamplingInterval, found.Config.PerformanceDiagnostics.SessionsSamplingInterval)
		}

		if found.Config.PerformanceDiagnostics.StatementsSamplingInterval != int64(statementSamplingInterval) {
			return fmt.Errorf("Cluster.Config.PerformanceDiagnostics.SessionsSamplingInterval must be %d, current %v",
				statementSamplingInterval, found.Config.PerformanceDiagnostics.StatementsSamplingInterval)
		}

		return nil
	}
}

func (suite testSuite) testAccCheckMDBMysqlClusterSettingsDiskSizeAutoscaling(r string, diskSizeLimit, plannedUsageThreshold, emergencyUsageThreshold int64) resource.TestCheckFunc {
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

		found, err := mysqlsdk.NewClusterClient(config.SDK).Get(context.Background(), &mysql.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Config.DiskSizeAutoscaling.DiskSizeLimit != sdkcommon.ToBytes(int(diskSizeLimit)) {
			return fmt.Errorf("Cluster.Config.DiskSizeAutoscaling.DiskSizeLimit must be %d, current %v",
				sdkcommon.ToBytes(int(diskSizeLimit)), found.Config.DiskSizeAutoscaling.DiskSizeLimit)
		}

		if found.Config.DiskSizeAutoscaling.PlannedUsageThreshold != plannedUsageThreshold {
			return fmt.Errorf("Cluster.Config.DiskSizeAutoscaling.PlannedUsageThreshold must be %d, current %v",
				plannedUsageThreshold, found.Config.DiskSizeAutoscaling.PlannedUsageThreshold)
		}

		if found.Config.DiskSizeAutoscaling.EmergencyUsageThreshold != emergencyUsageThreshold {
			return fmt.Errorf("Cluster.Config.DiskSizeAutoscaling.EmergencyUsageThreshold must be %d, current %v",
				emergencyUsageThreshold, found.Config.DiskSizeAutoscaling.EmergencyUsageThreshold)
		}

		return nil
	}
}

func (suite testSuite) testAccMDBMysqlGetHostNames(resource string, hostNames *[]string) resource.TestCheckFunc {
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

		hosts, err := svc_mysql.ListMysqlHosts(context.Background(), config, rs.Primary.ID)
		if err != nil {
			return err
		}

		for _, host := range hosts {
			*hostNames = append(*hostNames, host.Name)
		}

		return nil
	}
}

func (suite testSuite) testAccMDBMysqlCompareHostNames(resource string, oldHosts *[]string) resource.TestCheckFunc {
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

		currentHosts, err := svc_mysql.ListMysqlHosts(context.Background(), config, rs.Primary.ID)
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
			return fmt.Errorf("some MySQL host names changed")
		}

		return nil
	}
}

const mysqlVPCDependencies = `
resource "yandex_vpc_network" "foo" {}

resource "yandex_vpc_subnet" "foo_d" {
  zone           = "ru-central1-d"
  network_id     = yandex_vpc_network.foo.id
  v4_cidr_blocks = ["10.3.0.0/24"]
}

resource "yandex_vpc_security_group" "sg-x" {
  network_id     = yandex_vpc_network.foo.id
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

resource "yandex_vpc_security_group" "sg-y" {
  network_id     = yandex_vpc_network.foo.id
  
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

func testAccMDBMySQLClusterConfigMain(name, desc, environment string, deletionProtection bool) string {
	return fmt.Sprintf(mysqlVPCDependencies+`
resource "yandex_mdb_mysql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "%s"
  network_id  = yandex_vpc_network.foo.id
  version     = "5.7"
  labels = {
    test_key = "test_value"
  }

  mysql_config = {
    sql_mode                      = "ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION"
    innodb_print_all_deadlocks    = true
  }

  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 16
  }

  backup_window_start {
    hours   = 3
    minutes = 22
  }

  database {
    name = "testdb"
  }

  maintenance_window {
	type = "WEEKLY"
	day  = "SAT"
	hour = 12
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
      roles         = ["ALL", "INSERT"]
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }

  security_group_ids = [yandex_vpc_security_group.sg-x.id]
  deletion_protection = %t

  performance_diagnostics {
    enabled                      = true
    sessions_sampling_interval   = 300
    statements_sampling_interval = 400
  }

  backup_retain_period_days = 12
}
`, name, desc, environment, deletionProtection)
}

func testAccMDBMySQLClusterConfigWithConnectionManager(name string, enabled bool) string {
	return fmt.Sprintf(mysqlVPCDependencies+`
resource "yandex_mdb_mysql_cluster" "test_connection_manager" {
  name        = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.foo.id
  version     = "8.0"

  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 10
  }

  connection_manager {
    enabled = %t
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }
}
`, name, enabled)
}

func testAccMDBMySQLClusterVersionUpdate(name, desc string) string {
	return fmt.Sprintf(mysqlVPCDependencies+`
resource "yandex_mdb_mysql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.foo.id
  version     = "8.0"
  labels = {
    test_key = "test_value"
  }

  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 16
  }

  backup_window_start {
    hours   = 3
    minutes = 22
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
      roles         = ["ALL", "INSERT"]
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }

  security_group_ids = [yandex_vpc_security_group.sg-x.id]
}
`, name, desc)
}

func testAccMDBMySQLClusterConfigUpdated(name, desc string) string {
	return fmt.Sprintf(mysqlVPCDependencies+`
resource "yandex_mdb_mysql_cluster" "foo" {
  name        = "%s"
  description = "%s"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.foo.id
  version     = "8.0"

  labels = {
    new_key = "new_value"
  }
  
  maintenance_window {
	type = "WEEKLY"
    day  = "WED"
	hour = 22
  }
  
  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 24
  }

  disk_size_autoscaling {
    disk_size_limit           = 40
    planned_usage_threshold   = 70
    emergency_usage_threshold = 90
  }

  mysql_config = {
    sql_mode                      = "IGNORE_SPACE,NO_ENGINE_SUBSTITUTION,NO_ZERO_DATE,HIGH_NOT_PRECEDENCE"
    max_connections               = 10
    default_authentication_plugin = "MYSQL_NATIVE_PASSWORD"
    innodb_print_all_deadlocks    = true
  }

  access {
    web_sql = true
    data_lens = true
    data_transfer = true
    yandex_query = true
  }

  backup_window_start {
    hours   = 5
    minutes = 44
  }
    
  backup_retain_period_days = 13

  database {
    name = "testdb"
  }

  database {
    name = "new_testdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
      roles         = ["ALL", "DROP", "DELETE"]
    }

    connection_limits {
      max_questions_per_hour = 10
    }

    global_permissions = ["REPLICATION_SLAVE", "PROCESS"]

    authentication_plugin = "SHA256_PASSWORD"
  }

  user {
    name     = "mary"
    password = "password"

    permission {
      database_name = "testdb"
      roles         = ["ALL", "INSERT"]
    }

    permission {
      database_name = "new_testdb"
      roles         = ["ALL", "INSERT"]
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
	assign_public_ip = true
  }

  security_group_ids = [yandex_vpc_security_group.sg-x.id, yandex_vpc_security_group.sg-y.id]
  deletion_protection = false
}
`, name, desc)
}

func testAccMDBMysqlClusterHABasic(name, hosts string) string {
	return fmt.Sprintf(mysqlVPCDependencies+`
resource "yandex_vpc_subnet" "foo_a" {
  zone           = "ru-central1-a"
  network_id     = yandex_vpc_network.foo.id
  v4_cidr_blocks = ["10.5.0.0/24"]
}

resource "yandex_mdb_mysql_cluster" "foo" {
  name        = "%s"
  description = "MySQL High Availability Cluster Terraform Test"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.foo.id
  version     = "8.0"

  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 24
  }
 
  %s
}
`, name, hosts)
}

func testAccMDBMysqlClusterHA(name string) string {
	return testAccMDBMysqlClusterHABasic(name, `
  host {
	zone      = "ru-central1-d"
	subnet_id = yandex_vpc_subnet.foo_d.id
  }

  host {
    zone      = "ru-central1-a"
    subnet_id = yandex_vpc_subnet.foo_a.id
	assign_public_ip = true
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }

  maintenance_window {
	type = "ANYTIME"
  }
`)
}

func testAccMDBMysqlClusterHA2(name string) string {
	return testAccMDBMysqlClusterHABasic(name, `
  host {
	zone      = "ru-central1-d"
	subnet_id = yandex_vpc_subnet.foo_d.id
  }
	
  host {
    zone      = "ru-central1-a"
    subnet_id = yandex_vpc_subnet.foo_a.id
	assign_public_ip = true
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }

  maintenance_window {
	type = "ANYTIME"
  }
`)
}

func testAccMDBMysqlClusterHANamedWithCascade(name string) string {
	return testAccMDBMysqlClusterHABasic(name, `

  host {
	zone                    = "ru-central1-d"
	subnet_id               = yandex_vpc_subnet.foo_d.id
	name                    = "nd"
	replication_source_name = "nb"
  }

  host {
    zone      				= "ru-central1-a"
    subnet_id 				= yandex_vpc_subnet.foo_a.id
    name      				= "nc"
	replication_source_name = "na"
	assign_public_ip 		= true
  }

  host {
    zone             = "ru-central1-d"
    subnet_id        = yandex_vpc_subnet.foo_d.id
    name             = "na"
  }


  host {
    zone 		= "ru-central1-d"
    subnet_id   = yandex_vpc_subnet.foo_d.id
    name        = "nb"
  }

  maintenance_window {
	type = "ANYTIME"
  }
`)
}

func testAccMDBMysqlClusterHANamedChangePublicIP(name string) string {
	return testAccMDBMysqlClusterHABasic(name, `
  host {
	zone                    = "ru-central1-d"
	subnet_id               = yandex_vpc_subnet.foo_d.id
	name                    = "nd"
	replication_source_name = "nb"
	assign_public_ip 		= true
  }

  host {
	zone      				= "ru-central1-a"
	subnet_id 				= yandex_vpc_subnet.foo_a.id
	name      				= "nc"
	replication_source_name = "na"
  }

  host {
	zone             = "ru-central1-d"
	subnet_id        = yandex_vpc_subnet.foo_d.id
	name             = "na"
  }

  host {
	zone 		= "ru-central1-d"
	subnet_id   = yandex_vpc_subnet.foo_d.id
	name        = "nb"
  }

  maintenance_window {
	type = "ANYTIME"
  }
`)
}

func testAccMDBMysqlClusterWithBackupPriorities(name string) string {
	return testAccMDBMysqlClusterHABasic(name, `
  host {
	zone                    = "ru-central1-d"
	subnet_id               = yandex_vpc_subnet.foo_d.id
	name                    = "nd"
	replication_source_name = "nb"
	backup_priority 		= 10
  }

  host {
	zone      				= "ru-central1-a"
	subnet_id 				= yandex_vpc_subnet.foo_a.id
	name      				= "nc"
	replication_source_name = "na"
	assign_public_ip 		= true
	backup_priority 		= 5
  }

  host {
	zone             = "ru-central1-d"
	subnet_id        = yandex_vpc_subnet.foo_d.id
	name             = "na"
  }

  host {
	zone 		= "ru-central1-d"
	subnet_id   = yandex_vpc_subnet.foo_d.id
	name        = "nb"
  }

  maintenance_window {
	type = "ANYTIME"
  }
`)
}

func testAccMDBMysqlClusterWithPriorities(name string) string {
	return testAccMDBMysqlClusterHABasic(name, `
  host {
	zone                    = "ru-central1-d"
	subnet_id               = yandex_vpc_subnet.foo_d.id
	name                    = "nd"
	replication_source_name = "nb"
	priority 				= 10
  }

  host {
	zone      				= "ru-central1-a"
	subnet_id 				= yandex_vpc_subnet.foo_a.id
	name      				= "nc"
	replication_source_name = "na"
	assign_public_ip 		= true
	priority 				= 5
  }

  host {
	zone             = "ru-central1-d"
	subnet_id        = yandex_vpc_subnet.foo_d.id
	name             = "na"
  }

  host {
	zone 		= "ru-central1-d"
	subnet_id   = yandex_vpc_subnet.foo_d.id
	name        = "nb"
  }

  maintenance_window {
	type = "ANYTIME"
  }
`)
}

func testAccMDBMySQLClusterDiskEncrypted(name, desc string) string {
	return fmt.Sprintf(mysqlVPCDependencies+kmsfixtures.DiskEncryptionKeyResource+`
resource "yandex_mdb_mysql_cluster" "foo" {
  name           = "%s"
  description    = "%s"
  environment    = "PRESTABLE"
  network_id     = yandex_vpc_network.foo.id
  version        = "8.0"

  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 16
  }

  database {
    name = "testdb"
  }

  user {
    name     = "alice"
    password = "password"
    permission {
      database_name = "testdb"
      roles         = ["ALL"]
    }
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }

  disk_encryption_key_id = "${yandex_kms_symmetric_key.disk_encrypt.id}"
}
`, name, desc)
}

func testAccMDBMySQLClusterConfigRestore(resourceName string) string {
	return fmt.Sprintf(mysqlVPCDependencies+`
variable "name" {
  type = string
}

variable "backup_id" {
  type = string
  default = null
}

variable "source_cluster_id" {
  type = string
  default = null
}

variable "restore_time" {
  type = string
  default = null
}

variable "disk_size" {
  type = number
  default = 10
}

variable "disk_encryption" {
  type = bool
  default = false
}

variable "deletion_protection" {
  type = bool
  default = null
}

resource "yandex_kms_symmetric_key" "disk_encrypt" {
  count = var.disk_encryption ? 1 : 0
}

resource "yandex_mdb_mysql_cluster" "%s" {
  name        = var.name
  description = "MySQL Cluster Restore Test"
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.foo.id
  version     = "8.0"

  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = var.disk_size
  }

  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.foo_d.id
  }

  restore {
    backup_id         = var.backup_id
    source_cluster_id = var.source_cluster_id
    time              = var.restore_time
  }

  disk_encryption_key_id = var.disk_encryption ? yandex_kms_symmetric_key.disk_encrypt[0].id : null
  deletion_protection   = var.deletion_protection
}
`, resourceName)
}

// Requires an endpoint and folder where MySQL 9.7 creation and upgrades are enabled.
func TestAccMDBMySQLCluster_mysql97(t *testing.T) {
	t.Parallel()
	for _, resourceType := range []string{"yandex_mdb_mysql_cluster", "yandex_mdb_mysql_cluster_v2"} {
		for _, initialVersion := range []string{"9.7", "8.4"} {
			t.Run(resourceType+"/from_"+initialVersion, func(t *testing.T) {
				suite := testSuite{t: t}
				name := acctest.RandomWithPrefix("tf-mysql97")
				resourceName := resourceType + ".mysql97"
				var cluster mysql.Cluster
				var clusterID string
				checkID := func(s *terraform.State) error {
					id := s.RootModule().Resources[resourceName].Primary.ID
					if clusterID == "" {
						clusterID = id
					} else if clusterID != id {
						return fmt.Errorf("cluster was recreated: %s -> %s", clusterID, id)
					}
					return nil
				}
				importStep := resource.TestStep{
					ResourceName: resourceName, ImportState: true, ImportStateVerify: true,
					ImportStateVerifyIgnore: []string{"health"},
				}
				if resourceType == "yandex_mdb_mysql_cluster" {
					importStep.ImportStateVerifyIgnore = append(importStep.ImportStateVerifyIgnore,
						"host", "user", "database", "allow_regeneration_host")
				} else {
					importStep.ImportStateVerifyIgnore = append(importStep.ImportStateVerifyIgnore, "hosts")
				}
				updatedConfig := testAccMySQL97Config(resourceType, name, "9.7", 200, true)
				resetConfig := testAccMySQL97Config(resourceType, name, "9.7", 200, false)
				resource.Test(t, resource.TestCase{
					PreCheck:                 func() { acceptance.PreCheck(t) },
					ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
					CheckDestroy: func(s *terraform.State) error {
						cfg, err := acceptance.PluginSDKConfig(t)
						if err != nil {
							return err
						}
						for _, rs := range s.RootModule().Resources {
							if rs.Type != resourceType {
								continue
							}
							_, err := mysqlsdk.NewClusterClient(cfg.SDK).Get(context.Background(), &mysql.GetClusterRequest{ClusterId: rs.Primary.ID})
							if status.Code(err) != codes.NotFound {
								return fmt.Errorf("expected deleted MySQL cluster %s, got error: %v", rs.Primary.ID, err)
							}
						}
						return nil
					},
					Steps: []resource.TestStep{
						{
							Config: testAccMySQL97Config(resourceType, name, initialVersion, 100, true),
							Check: resource.ComposeTestCheckFunc(
								suite.testAccCheckMDBMySQLClusterExists(resourceName, &cluster), checkID,
								resource.TestCheckResourceAttr(resourceName, "version", initialVersion),
								resource.TestCheckResourceAttr(resourceName, "mysql_config.max_connections", "100"),
							),
						},
						importStep,
						{
							PreConfig: func() {
								if initialVersion != "8.4" {
									return
								}
								cfg, err := acceptance.PluginSDKConfig(t)
								if err != nil {
									t.Fatal(err)
								}
								if err := waitForMySQLClusterReadyForUpgrade(t.Context(), mysqlsdk.NewClusterClient(cfg.SDK), clusterID); err != nil {
									t.Fatal(err)
								}
							},
							Config: updatedConfig,
							ConfigPlanChecks: resource.ConfigPlanChecks{
								PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
							},
							Check: resource.ComposeTestCheckFunc(
								suite.testAccCheckMDBMySQLClusterExists(resourceName, &cluster), checkID,
								resource.TestCheckResourceAttr(resourceName, "version", "9.7"),
								resource.TestCheckResourceAttr(resourceName, "mysql_config.max_connections", "200"),
								resource.TestCheckResourceAttr(resourceName, "mysql_config.replica_parallel_workers", "4"),
								resource.TestCheckResourceAttr(resourceName, "mysql_config.rpl_semi_sync_source_wait_for_replica_count", "1"),
								resource.TestCheckResourceAttr(resourceName, "mysql_config.innodb_redo_log_capacity", "536870912"),
								resource.TestCheckResourceAttr(resourceName, "mysql_config.sql_mode", "INTERPRET_UTF8_AS_UTF8MB4"),
							),
						},
						importStep,
						{
							Config: resetConfig,
							Check: resource.ComposeTestCheckFunc(
								suite.testAccCheckMDBMySQLClusterExists(resourceName, &cluster), checkID,
								resource.TestCheckResourceAttr(resourceName, "mysql_config.%", "1"),
								resource.TestCheckResourceAttr(resourceName, "mysql_config.max_connections", "200"),
								func(*terraform.State) error {
									cfg := cluster.GetConfig().GetMysqlConfig_9_7().GetUserConfig()
									if cfg == nil || cfg.GetMaxConnections().GetValue() != 200 ||
										cfg.ReplicaParallelWorkers != nil || cfg.RplSemiSyncSourceWaitForReplicaCount != nil ||
										cfg.InnodbRedoLogCapacity != nil || len(cfg.SqlMode) != 0 {
										return fmt.Errorf("settings were not reset in the API: %v", cfg)
									}
									return nil
								},
							),
						},
						importStep,
					},
				})
			})
		}
	}
}

func waitForMySQLClusterReadyForUpgrade(ctx context.Context, client mysqlsdk.ClusterClient, clusterID string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	var lastCluster *mysql.Cluster
	var lastHosts []string
	check := func() (bool, error) {
		probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		cluster, err := client.Get(probeCtx, &mysql.GetClusterRequest{ClusterId: clusterID})
		if err != nil {
			return false, fmt.Errorf("get cluster: %w", err)
		}
		lastCluster = cluster
		hosts, err := client.HostsIterator(probeCtx, &mysql.ListClusterHostsRequest{ClusterId: clusterID}).TakeAll()
		if err != nil {
			return false, fmt.Errorf("list hosts: %w", err)
		}
		aliveRoles := make(map[mysql.Host_Role]bool)
		lastHosts = lastHosts[:0]
		for _, host := range hosts {
			lastHosts = append(lastHosts, fmt.Sprintf("%s=%s/%s", host.GetName(), host.GetRole(), host.GetHealth()))
			if host.GetHealth() == mysql.Host_ALIVE {
				aliveRoles[host.GetRole()] = true
			}
		}
		return cluster.GetStatus() == mysql.Cluster_RUNNING && cluster.GetHealth() == mysql.Cluster_ALIVE &&
			len(hosts) == 2 && aliveRoles[mysql.Host_MASTER] && aliveRoles[mysql.Host_REPLICA], nil
	}

	for {
		ready, err := check()
		if ready {
			return nil
		}
		code := status.Code(err)
		if err == nil || code == codes.Unavailable || code == codes.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded) {
			select {
			case <-time.After(10 * time.Second):
				continue
			case <-ctx.Done():
				err = errors.Join(ctx.Err(), err)
			}
		}
		return fmt.Errorf("waiting for MySQL cluster %s before upgrade (status=%s health=%s hosts=%v): %w",
			clusterID, lastCluster.GetStatus(), lastCluster.GetHealth(), lastHosts, err)
	}
}

func testAccMySQL97Config(resourceType, name, version string, maxConnections int, withVersionSettings bool) string {
	// A semi-sync acknowledgement count of one requires an HA replica.
	hosts := `
  host {
    zone      = "ru-central1-d"
    subnet_id = yandex_vpc_subnet.mysql97.id
  }
  host {
    zone      = "ru-central1-a"
    subnet_id = yandex_vpc_subnet.mysql97_a.id
  }`
	if resourceType == "yandex_mdb_mysql_cluster_v2" {
		hosts = `
  hosts = {
    main = {
      zone      = "ru-central1-d"
      subnet_id = yandex_vpc_subnet.mysql97.id
    }
    replica = {
      zone      = "ru-central1-a"
      subnet_id = yandex_vpc_subnet.mysql97_a.id
    }
  }`
	}
	settings := ""
	if withVersionSettings {
		// The API minimum is 256 MiB per log file; the upgrade preserves two files as 512 MiB total capacity.
		if version == "8.4" {
			settings = `
    slave_parallel_workers                   = 4
    rpl_semi_sync_master_wait_for_slave_count = 1
    innodb_log_file_size                     = 268435456`
			if resourceType == "yandex_mdb_mysql_cluster" {
				// The legacy resource reads the effective sql_mode back into state on 8.4.
				settings += `
    sql_mode                                 = "STRICT_TRANS_TABLES"`
			}
		} else {
			settings = `
    replica_parallel_workers                   = 4
    rpl_semi_sync_source_wait_for_replica_count = 1
    innodb_redo_log_capacity                   = 536870912
    sql_mode                                  = "INTERPRET_UTF8_AS_UTF8MB4"`
		}
	}
	return fmt.Sprintf(`
resource "yandex_vpc_network" "mysql97" {}
resource "yandex_vpc_subnet" "mysql97" {
  zone           = "ru-central1-d"
  network_id     = yandex_vpc_network.mysql97.id
  v4_cidr_blocks = ["10.97.0.0/24"]
}
resource "yandex_vpc_subnet" "mysql97_a" {
  zone           = "ru-central1-a"
  network_id     = yandex_vpc_network.mysql97.id
  v4_cidr_blocks = ["10.97.1.0/24"]
}
resource %q "mysql97" {
  name        = %q
  environment = "PRESTABLE"
  network_id  = yandex_vpc_network.mysql97.id
  version     = %q
  resources {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 16
  }
  mysql_config = {
    max_connections = %d
    %s
  }
  %s
}
`, resourceType, name, version, maxConnections, settings, hosts)
}

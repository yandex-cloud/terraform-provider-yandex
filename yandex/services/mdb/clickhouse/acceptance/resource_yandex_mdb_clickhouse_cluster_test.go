package acceptance

import (
	"context"
	"fmt"
	"log"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	mdbsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/sdkcommon"

	kmssdk "github.com/yandex-cloud/go-sdk/v2/services/kms/v1"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/clickhouse/v1"
	iamfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testfixtures"

	kmsfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/kms/testfixtures"

	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	cfg "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/clickhouse/v1/config"

	clickhousesdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/clickhouse/v1"

	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"

	svc_clickhouse "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/clickhouse/pluginsdk"
)

const (
	chVersion        = "25.8"
	chUpdatedVersion = "26.3"

	chResourceType         = "yandex_mdb_clickhouse_cluster"
	chResourceFoo          = chResourceType + ".foo"
	chResourceSharded      = chResourceType + ".bar"
	chResourceCloudStorage = chResourceType + ".cloud"
	chResourceKeeper       = chResourceType + ".keeper"

	MaintenanceWindowAnytime = "type = \"ANYTIME\""
	MaintenanceWindowWeekly  = "type = \"WEEKLY\"\n    day  = \"FRI\"\n    hour = 20"
)

var StorageEndpointUrl = getStorageEndpointUrl()

func getStorageEndpointUrl() string {
	rawUrl := os.Getenv("YC_STORAGE_ENDPOINT_URL")
	const protocol = "https://"
	if strings.HasPrefix(rawUrl, protocol) {
		return rawUrl
	}
	return fmt.Sprintf("%s%s", protocol, rawUrl)
}

func mdbClickHouseClusterImportStep(name string) resource.TestStep {
	return resource.TestStep{
		ResourceName:      name,
		ImportState:       true,
		ImportStateVerify: true,
		ImportStateVerifyIgnore: []string{
			"user",                              // passwords are not returned
			"host",                              // zookeeper hosts are not imported by default
			"zookeeper",                         // zookeeper spec is not imported by default
			"health",                            // volatile value
			"copy_schema_on_new_hosts",          // special parameter
			"admin_password",                    // passwords are not returned
			"admin_password_wo_version",         // write-only password versions are not returned
			"clickhouse.0.config.0.kafka",       // passwords are not returned
			"clickhouse.0.config.0.kafka_topic", // passwords are not returned
			"clickhouse.0.config.0.rabbitmq",    // passwords are not returned
			"shard",                             // MDB-32162
			"generate_password",                 // generate_password are not returned
		},
	}
}

// Test that a ClickHouse Cluster can be created, updated and destroyed
func TestAccMDBClickHouseCluster_full(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse")
	folderID := acceptance.FolderID()
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-bucket")
	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBClickHouseClusterDestroy,
		Steps: []resource.TestStep{
			// Create ClickHouse Cluster with anytime maintenance_window
			{
				Config: testAccMDBClickHouseClusterConfigMain(chName, "Step 1", "PRESTABLE", false, bucketName, rInt, MaintenanceWindowAnytime),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),

					resource.TestCheckResourceAttr(chResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "service_account_id"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "host.0.fqdn"),

					resource.TestCheckResourceAttr(chResourceFoo, "access.0.web_sql", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.data_lens", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.metrika", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.serverless", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.data_transfer", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.yandex_query", "true"),

					testAccCheckMDBClickHouseClusterContainsLabel(&r, "test_key", "test_value"),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceFoo, map[string][]string{"john": {"testdb"}},
						map[string]map[string]interface{}{
							"john": {
								"add_http_cors_header":          true,
								"connect_timeout":               42000,
								"count_distinct_implementation": "uniq_combined_64"}},
						map[string][]map[string]interface{}{},
					),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceFoo, []string{"testdb"}),
					suite.testAccCheckMDBClickHouseClusterHasFormatSchemas(chResourceFoo, map[string]map[string]string{}),
					// testAccCheckMDBClickHouseClusterHasMlModels(chResource, map[string]map[string]string{}),
					statecheck.CheckCreatedAtAttr(chResourceFoo),
					resource.TestCheckResourceAttr(chResourceFoo, "maintenance_window.0.type", "ANYTIME"),
					resource.TestCheckResourceAttr(chResourceFoo, "deletion_protection", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "backup_retain_period_days", "12"),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// Update ClickHouse Cluster with weekly maintenance_window
			{
				Config: testAccMDBClickHouseClusterConfigMain(chName, "Step 2", "PRESTABLE", true, bucketName, rInt, MaintenanceWindowWeekly),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),

					resource.TestCheckResourceAttr(chResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "service_account_id"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "host.0.fqdn"),

					resource.TestCheckResourceAttr(chResourceFoo, "access.0.web_sql", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.data_lens", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.metrika", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.serverless", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.data_transfer", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "access.0.yandex_query", "true"),

					testAccCheckMDBClickHouseClusterContainsLabel(&r, "test_key", "test_value"),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceFoo, map[string][]string{"john": {"testdb"}},
						map[string]map[string]interface{}{
							"john": {
								"add_http_cors_header":          true,
								"connect_timeout":               42000,
								"count_distinct_implementation": "uniq_combined_64"}},
						map[string][]map[string]interface{}{},
					),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceFoo, []string{"testdb"}),
					suite.testAccCheckMDBClickHouseClusterHasFormatSchemas(chResourceFoo, map[string]map[string]string{}),
					// testAccCheckMDBClickHouseClusterHasMlModels(chResource, map[string]map[string]string{}),
					statecheck.CheckCreatedAtAttr(chResourceFoo),
					resource.TestCheckResourceAttr(chResourceFoo, "maintenance_window.0.type", "WEEKLY"),
					resource.TestCheckResourceAttr(chResourceFoo, "maintenance_window.0.day", "FRI"),
					resource.TestCheckResourceAttr(chResourceFoo, "maintenance_window.0.hour", "20"),
					resource.TestCheckResourceAttr(chResourceFoo, "deletion_protection", "true"),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// test 'deletion_protection'
			{
				Config:      testAccMDBClickHouseClusterConfigMain(chName, "Step 3", "PRODUCTION", true, bucketName, rInt, MaintenanceWindowWeekly),
				ExpectError: regexp.MustCompile(".*The operation was rejected because cluster has 'deletion_protection' = ON.*"),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// Change some options
			{
				Config: testAccMDBClickHouseClusterConfigUpdated(chName, "Step 4", bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),

					resource.TestCheckResourceAttr(chResourceFoo, "security_group_ids.#", "2"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "host.0.fqdn"),
					testAccCheckMDBClickHouseClusterContainsLabel(&r, "new_key", "new_value"),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceFoo, map[string][]string{"john": {"testdb"}, "mary": {"newdb", "testdb"}},
						map[string]map[string]interface{}{
							"john": {
								"add_http_cors_header":          true,
								"connect_timeout":               44000,
								"count_distinct_implementation": "uniq_combined_64"}},
						map[string][]map[string]interface{}{
							"mary": {
								{"interval_duration": 3600000, "queries": 1000},
								{"interval_duration": 79800000, "queries": 5000},
							},
						},
					),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceFoo, []string{"testdb", "newdb"}),
					suite.testAccCheckMDBClickHouseClusterHasFormatSchemas(chResourceFoo, map[string]map[string]string{
						"test_schema": {
							"type": "FORMAT_SCHEMA_TYPE_CAPNPROTO",
							"uri":  fmt.Sprintf("%s/%s/test.capnp", StorageEndpointUrl, bucketName),
						},
					}),
					// disabled in old resource, extensions will be supported in new resource
					// testAccCheckMDBClickHouseClusterHasMlModels(chResource, map[string]map[string]string{
					// 	"test_model": {
					// 		"type": "ML_MODEL_TYPE_CATBOOST",
					// 		"uri":  fmt.Sprintf("%s/%s/model.bin", StorageEndpointUrl, bucketName),
					// 	},
					// }),
					statecheck.CheckCreatedAtAttr(chResourceFoo),
					resource.TestCheckResourceAttr(chResourceFoo, "maintenance_window.0.type", "ANYTIME"),
					resource.TestCheckResourceAttr(chResourceFoo, "cloud_storage.0.enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "deletion_protection", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "backup_retain_period_days", "13"),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// Check quota, schemas, model, users
			{
				Config: testAccMDBClickHouseClusterConfigUser(chName, "Step 5", bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),

					resource.TestCheckResourceAttr(chResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "host.0.fqdn"),
					testAccCheckMDBClickHouseClusterContainsLabel(&r, "new_key", "new_value"),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceFoo, map[string][]string{"john": {"testdb"}, "mary": {"newdb", "testdb"}},
						map[string]map[string]interface{}{
							"john": {
								"add_http_cors_header":          true,
								"connect_timeout":               44000,
								"count_distinct_implementation": "uniq_hll_12"}},
						map[string][]map[string]interface{}{
							"mary": {
								{"interval_duration": 3600000, "queries": 2000},
								{"interval_duration": 7200000, "queries": 3000},
								{"interval_duration": 79800000, "queries": 5000},
							},
						},
					),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceFoo, []string{"testdb", "newdb"}),
					statecheck.CheckCreatedAtAttr(chResourceFoo),
					suite.testAccCheckMDBClickHouseClusterHasFormatSchemas(chResourceFoo, map[string]map[string]string{
						"test_schema": {
							"type": "FORMAT_SCHEMA_TYPE_CAPNPROTO",
							"uri":  fmt.Sprintf("%s/%s/test2.capnp", StorageEndpointUrl, bucketName),
						},
						"test_schema2": {
							"type": "FORMAT_SCHEMA_TYPE_PROTOBUF",
							"uri":  fmt.Sprintf("%s/%s/test.proto", StorageEndpointUrl, bucketName),
						},
					}),
					// disabled in old resource, extensions will be supported in new resource
					// testAccCheckMDBClickHouseClusterHasMlModels(chResource, map[string]map[string]string{
					// 	"test_model": {
					// 		"type": "ML_MODEL_TYPE_CATBOOST",
					// 		"uri":  fmt.Sprintf("%s/%s/model.bin", StorageEndpointUrl, bucketName),
					// 	},
					// 	"test_model2": {
					// 		"type": "ML_MODEL_TYPE_CATBOOST",
					// 		"uri":  fmt.Sprintf("%s/%s/model.bin", StorageEndpointUrl, bucketName),
					// 	},
					// }),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// Enable sql_user_management and sql_database_management - requires replacement
			{
				Config: testAccMDBClickHouseClusterConfigSqlManaged(chName, "Step 6", bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),

					resource.TestCheckResourceAttrSet(chResourceFoo, "host.0.fqdn"),
					testAccCheckMDBClickHouseClusterContainsLabel(&r, "test_key", "test_value"),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceFoo, map[string][]string{}, map[string]map[string]interface{}{}, map[string][]map[string]interface{}{}),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceFoo, []string{}),
					statecheck.CheckCreatedAtAttr(chResourceFoo)),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
		},
	})
}

// Test that a Keeper-based ClickHouse Cluster can be created and destroyed
func TestAccMDBClickHouseCluster_keeper(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse-keeper")
	chDesc := "ClickHouse Cluster Keeper Test"
	folderID := acceptance.FolderID()
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-bucket")
	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBClickHouseClusterDestroy,
		Steps: []resource.TestStep{
			// Enable embedded_keeper
			{
				Config: testAccMDBClickHouseClusterConfigEmbeddedKeeper(chName, chDesc, bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceKeeper, &r, 1),
					resource.TestCheckResourceAttr(chResourceKeeper, "name", chName),
					resource.TestCheckResourceAttr(chResourceKeeper, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceKeeper, "description", chDesc),
					resource.TestCheckResourceAttrSet(chResourceKeeper, "host.0.fqdn"),
					testAccCheckMDBClickHouseClusterContainsLabel(&r, "test_key", "test_value"),
					testAccCheckMDBClickHouseClusterHasResources(&r, "s2.micro", "network-ssd", 17179869184),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceKeeper, map[string][]string{}, map[string]map[string]interface{}{}, map[string][]map[string]interface{}{}),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceKeeper, []string{}),
					statecheck.CheckCreatedAtAttr(chResourceKeeper)),
			},
			mdbClickHouseClusterImportStep(chResourceKeeper),
		},
	})
}

/**
* Test that a sharded ClickHouse Cluster can be created, updated and destroyed.
* Also it checks changes shard's configuration.
 */
func TestAccMDBClickHouseCluster_sharded(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse-sharded")
	folderID := acceptance.FolderID()
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-bucket")
	rInt := acctest.RandInt()

	const createClusterDiskSize = 10
	const createSecondShardDiskSize = 12

	const updateClusterDiskSize = 15

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBClickHouseClusterDestroy,
		Steps: []resource.TestStep{
			// Create sharded ClickHouse Cluster
			{
				Config: testAccMDBClickHouseClusterConfigSharded(chName, createClusterDiskSize, createClusterDiskSize, createSecondShardDiskSize, bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceSharded, &r, 2),
					resource.TestCheckResourceAttr(chResourceSharded, "name", chName),
					resource.TestCheckResourceAttr(chResourceSharded, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.name", "shard1"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.weight", "11"),

					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.resources.0.disk_size", strconv.Itoa(createClusterDiskSize)),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.resources.0.resource_preset_id", "s3-c2-m8"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.resources.0.disk_type_id", "network-ssd"),

					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.name", "shard2"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.weight", "22"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.resources.0.disk_size", strconv.Itoa(createSecondShardDiskSize)),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.resources.0.resource_preset_id", "s3-c4-m16"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.resources.0.disk_type_id", "network-ssd"),

					resource.TestCheckResourceAttrSet(chResourceSharded, "host.0.fqdn"),
					suite.testAccCheckMDBClickHouseClusterHasShards(&r, []string{"shard1", "shard2"}),
					suite.testAccCheckMDBClickHouseClusterHasShardGroups(&r, map[string][]string{
						"test_group":   {"shard1", "shard2"},
						"test_group_2": {"shard1"},
					}),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceSharded, map[string][]string{"john": {"testdb"}}, map[string]map[string]interface{}{}, map[string][]map[string]interface{}{}),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceSharded, []string{"testdb"}),
					statecheck.CheckCreatedAtAttr(chResourceSharded),
				),
			},
			mdbClickHouseClusterImportStep(chResourceSharded),
			// Add new shard, delete old shard
			{
				Config: testAccMDBClickHouseClusterConfigShardedUpdated(chName, updateClusterDiskSize, bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceSharded, &r, 2),
					resource.TestCheckResourceAttr(chResourceSharded, "name", chName),
					resource.TestCheckResourceAttr(chResourceSharded, "folder_id", folderID),

					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.name", "shard1"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.weight", "110"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.resources.0.disk_size", strconv.Itoa(updateClusterDiskSize)),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.0.resources.0.resource_preset_id", "s3-c2-m8"),

					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.name", "shard3"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.weight", "330"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.resources.0.disk_size", strconv.Itoa(updateClusterDiskSize)),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.resources.0.resource_preset_id", "s3-c2-m8"),
					resource.TestCheckResourceAttr(chResourceSharded, "shard.1.resources.0.disk_type_id", "network-ssd"),

					resource.TestCheckResourceAttrSet(chResourceSharded, "host.0.fqdn"),
					suite.testAccCheckMDBClickHouseClusterHasShards(&r, []string{"shard1", "shard3"}),
					suite.testAccCheckMDBClickHouseClusterHasShardGroups(&r, map[string][]string{
						"test_group":   {"shard1", "shard3"},
						"test_group_3": {"shard1"},
					}),
					testAccCheckMDBClickHouseClusterHasResources(&r, "s3-c2-m8", "network-ssd", sdkcommon.ToBytes(updateClusterDiskSize)),
					suite.testAccCheckMDBClickHouseClusterHasUsers(chResourceSharded, map[string][]string{"john": {"testdb"}}, map[string]map[string]interface{}{}, map[string][]map[string]interface{}{}),
					suite.testAccCheckMDBClickHouseClusterHasDatabases(chResourceSharded, []string{"testdb"}),
					statecheck.CheckCreatedAtAttr(chResourceSharded),
				),
			},
			mdbClickHouseClusterImportStep(chResourceSharded),
		},
	})
}

// Test that a ClickHouse Cluster with cloud storage can be created
func TestAccMDBClickHouseCluster_cloud_storage(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse-cloud-storage")
	chDesc := "ClickHouse Cloud Storage Cluster Terraform Test"
	folderID := acceptance.FolderID()
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-bucket")
	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBClickHouseClusterDestroy,
		Steps: []resource.TestStep{
			// Create ClickHouse Cluster with cloud storage
			{
				Config: testAccMDBClickHouseClusterConfigDefaultCloudStorage(chName, chDesc, bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceCloudStorage, &r, 1),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "name", chName),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "description", chDesc),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "cloud_storage.0.enabled", "false"),
					statecheck.CheckCreatedAtAttr(chResourceCloudStorage)),
			},
			mdbClickHouseClusterImportStep(chResourceCloudStorage),
			// Update ClickHouse Cluster with cloud storage
			{
				Config: testAccMDBClickHouseClusterConfigCloudStorage(chName, chDesc, bucketName, rInt, false, 0.0, false, 0, false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceCloudStorage, &r, 1),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "name", chName),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "description", chDesc),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "cloud_storage.0.enabled", "false"),
					statecheck.CheckCreatedAtAttr(chResourceCloudStorage)),
			},
			mdbClickHouseClusterImportStep(chResourceCloudStorage),
			// Update ClickHouse Cluster with cloud storage with all params
			{
				Config: testAccMDBClickHouseClusterConfigCloudStorage(chName, chDesc, bucketName, rInt, true, 0.5, true, 214748364, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceCloudStorage, &r, 1),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "name", chName),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "description", chDesc),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "cloud_storage.0.enabled", "true"),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "cloud_storage.0.move_factor", "0.5"),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "cloud_storage.0.data_cache_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "cloud_storage.0.data_cache_max_size", "214748364"),
					resource.TestCheckResourceAttr(chResourceCloudStorage, "cloud_storage.0.prefer_not_to_merge", "true"),
					statecheck.CheckCreatedAtAttr(chResourceCloudStorage)),
			},
			mdbClickHouseClusterImportStep(chResourceCloudStorage),
		},
	})
}

// Test that a ClickHouse Cluster version and resources could be updated simultaneously.
func TestAccMDBClickHouseCluster_ClusterResources(t *testing.T) {
	suite := testSuite{t: t}
	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse-cluster-resources")
	folderID := acceptance.FolderID()
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-bucket")
	rInt := acctest.RandInt()

	firstStep := &clickhouse.Resources{
		ResourcePresetId: "s2.micro",
		DiskTypeId:       "network-ssd",
		DiskSize:         10737418240,
	}

	secondStep := &clickhouse.Resources{
		ResourcePresetId: "s2.small",
		DiskTypeId:       "network-ssd",
		DiskSize:         17179869184,
	}

	thirdStepCluster := &clickhouse.Resources{
		ResourcePresetId: "s2.micro",
		DiskTypeId:       "network-ssd",
		DiskSize:         19327352832,
	}

	thirdStepZookeeper := &clickhouse.Resources{
		ResourcePresetId: "s2.micro",
		DiskTypeId:       "network-ssd",
		DiskSize:         10737418240,
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBClickHouseClusterDestroy,
		Steps: []resource.TestStep{
			// Create ClickHouse Cluster
			{
				Config: testAccMDBClickHouseClusterResources(chName, "Cluster for TestAccMDBClickHouseCluster_ClusterResources", bucketName, rInt, chVersion, firstStep),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceFoo, "version", chVersion),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.resources.0.resource_preset_id", firstStep.ResourcePresetId),
					testAccCheckMDBClickHouseClusterHasResources(&r, firstStep.ResourcePresetId, firstStep.DiskTypeId, firstStep.DiskSize),
					statecheck.CheckCreatedAtAttr(chResourceFoo)),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// Update ClickHouse version only
			{
				Config: testAccMDBClickHouseClusterResources(chName, "Cluster for TestAccMDBClickHouseCluster_ClusterResources", bucketName, rInt, chUpdatedVersion, firstStep),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceFoo, "version", chUpdatedVersion),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.resources.0.resource_preset_id", firstStep.ResourcePresetId),

					statecheck.CheckCreatedAtAttr(chResourceFoo)),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// Downgrade ClickHouse version and cluster resources
			{
				Config: testAccMDBClickHouseClusterResources(chName, "Cluster for TestAccMDBClickHouseCluster_ClusterResources", bucketName, rInt, chVersion, secondStep),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceFoo, "version", chVersion),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.resources.0.resource_preset_id", secondStep.ResourcePresetId),
					testAccCheckMDBClickHouseClusterHasResources(&r, secondStep.ResourcePresetId, secondStep.DiskTypeId, secondStep.DiskSize),

					statecheck.CheckCreatedAtAttr(chResourceFoo)),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			// Add host without coordinator hosts, implicit ZooKeeper is forbidden
			{
				Config:      testAccMDBClickHouseClusterResourceCoordinators(chName, "Cluster for TestAccMDBClickHouseCluster_ClusterResources", bucketName, rInt, chVersion, thirdStepCluster, thirdStepZookeeper, ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`requires\s+a\s+coordinator:\s+add\s+KEEPER\s+hosts`),
			},
			// Add ZooKeeper hosts, forbidden for cluster without coordinator
			{
				Config:      testAccMDBClickHouseClusterResourceCoordinators(chName, "Cluster for TestAccMDBClickHouseCluster_ClusterResources", bucketName, rInt, chVersion, thirdStepCluster, thirdStepZookeeper, "ZOOKEEPER"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`ZooKeeper\s+cannot\s+be\s+added\s+to\s+a\s+ClickHouse\s+cluster`),
			},
			// Add host with Keeper hosts
			{
				Config: testAccMDBClickHouseClusterResourceCoordinators(chName, "Cluster for TestAccMDBClickHouseCluster_ClusterResources", bucketName, rInt, chVersion, thirdStepCluster, thirdStepZookeeper, "KEEPER"),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 5),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),

					resource.TestCheckResourceAttr(chResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "host.0.fqdn"),
					resource.TestCheckResourceAttrSet(chResourceFoo, "host.1.fqdn"),
					testAccCheckMDBClickHouseClusterHasResources(&r, thirdStepCluster.ResourcePresetId, thirdStepCluster.DiskTypeId, thirdStepCluster.DiskSize),
					testAccCheckMDBClickHouseZooKeeperSubclusterHasResources(&r, thirdStepZookeeper.ResourcePresetId, thirdStepZookeeper.DiskTypeId, thirdStepZookeeper.DiskSize),
					statecheck.CheckCreatedAtAttr(chResourceFoo),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
		},
	})
}

func TestAccMDBClickHouseCluster_UserSettings(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse")
	folderID := acceptance.FolderID()
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-bucket")
	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBClickHouseClusterDestroy,
		Steps: []resource.TestStep{
			// Create ClickHouse Cluster with specify user settings
			{
				Config: testAccMDBClickHouseClusterConfigExpandUserParams(chName, "Step 1", "PRESTABLE", bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.generate_password", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.connection_manager.%", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_concurrent_queries_for_user", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_profiler_step", "4194304"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_profiler_sample_probability", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.insert_null_as_default", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.allow_suspicious_low_cardinality_types", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.connect_timeout_with_failover", "50"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.allow_introspection_functions", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_threads", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.wait_for_async_insert", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.wait_for_async_insert_timeout", "1000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_max_data_size", "100000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_busy_timeout", "200"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_stale_timeout", "1000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.timeout_before_checking_execution_speed", "1000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.cancel_http_readonly_queries_on_client_close", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.flatten_nested", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.format_regexp", "regexp1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.format_regexp_skip_unmatched", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_http_get_redirects", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_final_threads", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.input_format_import_nested_json", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.input_format_parallel_parsing", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_read_buffer_size", "1048576"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.local_filesystem_read_method", "pread"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.remote_filesystem_read_method", "read"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.insert_keeper_max_retries", "21"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_temporary_data_on_disk_size_for_user", "1048577"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_temporary_data_on_disk_size_for_query", "1048578"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_parser_depth", "1000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_overcommit_ratio_denominator", "1048579"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_overcommit_ratio_denominator_for_user", "1048580"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_usage_overcommit_max_wait_microseconds", "1048581"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.log_query_threads", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_insert_threads", "10"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.use_hedged_requests", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.idle_connection_timeout", "300000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.load_balancing", "first_or_random"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.prefer_localhost_replica", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.date_time_input_format", "best_effort"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.date_time_output_format", "simple"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.join_algorithm.#", "2"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.format_avro_schema_registry_url", "atest"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.data_type_default_nullable", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.http_max_field_name_size", "2101"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.http_max_field_value_size", "2102"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_use_adaptive_busy_timeout", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.log_queries_probability", "0.5"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.log_processors_profiles", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.use_query_cache", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.enable_reads_from_query_cache", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.enable_writes_to_query_cache", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_min_query_runs", "2201"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_min_query_duration", "2202"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_ttl", "2203"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_max_entries", "2204"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_max_size_in_bytes", "2205"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_tag", "qtest"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_share_between_users", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.ignore_materialized_views_with_dropped_target_table", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.enable_analyzer", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.s3_use_adaptive_timeouts", "false"),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			{
				Config: testAccMDBClickHouseClusterConfigExpandUserParamsUpdated(chName, "Step 2", "PRESTABLE", bucketName, rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.generate_password", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.connection_manager.%", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_concurrent_queries_for_user", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_profiler_step", "4194301"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_profiler_sample_probability", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.insert_null_as_default", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.allow_suspicious_low_cardinality_types", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.connect_timeout_with_failover", "51"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.allow_introspection_functions", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_threads", "17"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.wait_for_async_insert", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.wait_for_async_insert_timeout", "2000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_max_data_size", "100001"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_busy_timeout", "201"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_stale_timeout", "1001"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.timeout_before_checking_execution_speed", "2000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.cancel_http_readonly_queries_on_client_close", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.flatten_nested", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.format_regexp", "regexp2"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.format_regexp_skip_unmatched", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_http_get_redirects", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_final_threads", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.input_format_import_nested_json", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.input_format_parallel_parsing", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_read_buffer_size", "1048578"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.local_filesystem_read_method", "read"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.remote_filesystem_read_method", "threadpool"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.insert_keeper_max_retries", "42"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_temporary_data_on_disk_size_for_user", "2048577"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_temporary_data_on_disk_size_for_query", "2048578"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_parser_depth", "2000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_overcommit_ratio_denominator", "2048579"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_overcommit_ratio_denominator_for_user", "2048580"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.memory_usage_overcommit_max_wait_microseconds", "2048581"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.log_query_threads", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.max_insert_threads", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.use_hedged_requests", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.idle_connection_timeout", "500000"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.load_balancing", "nearest_hostname"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.prefer_localhost_replica", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.date_time_input_format", "basic"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.date_time_output_format", "iso"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.join_algorithm.#", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.format_avro_schema_registry_url", "atest1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.data_type_default_nullable", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.http_max_field_name_size", "3101"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.http_max_field_value_size", "3102"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.async_insert_use_adaptive_busy_timeout", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.log_queries_probability", "0.6"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.log_processors_profiles", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.use_query_cache", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.enable_reads_from_query_cache", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.enable_writes_to_query_cache", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_min_query_runs", "3201"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_min_query_duration", "3202"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_ttl", "3203"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_max_entries", "3204"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_max_size_in_bytes", "3205"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_tag", "qtest1"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.query_cache_share_between_users", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.ignore_materialized_views_with_dropped_target_table", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.enable_analyzer", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "user.0.settings.0.s3_use_adaptive_timeouts", "true"),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
		},
	})
}

func TestAccMDBClickHouseCluster_CheckClickhouseConfig(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse")
	folderID := acceptance.FolderID()
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-bucket")
	rInt := acctest.RandInt()

	configForFirstStep := &cfg.ClickhouseConfig{
		MergeTree: &cfg.ClickhouseConfig_MergeTree{
			ReplicatedDeduplicationWindow:                  &wrappers.Int64Value{Value: 1000},
			ReplicatedDeduplicationWindowSeconds:           &wrappers.Int64Value{Value: 1000},
			PartsToDelayInsert:                             &wrappers.Int64Value{Value: 110001},
			PartsToThrowInsert:                             &wrappers.Int64Value{Value: 11001},
			InactivePartsToDelayInsert:                     &wrappers.Int64Value{Value: 101},
			InactivePartsToThrowInsert:                     &wrappers.Int64Value{Value: 110},
			MaxReplicatedMergesInQueue:                     &wrappers.Int64Value{Value: 11000},
			NumberOfFreeEntriesInPoolToLowerMaxSizeOfMerge: &wrappers.Int64Value{Value: 15},
			MaxBytesToMergeAtMinSpaceInPool:                &wrappers.Int64Value{Value: 11000},
			MaxBytesToMergeAtMaxSpaceInPool:                &wrappers.Int64Value{Value: 16106127300},
			MinBytesForWidePart:                            &wrappers.Int64Value{Value: 0},
			MinRowsForWidePart:                             &wrappers.Int64Value{Value: 0},
			TtlOnlyDropParts:                               &wrappers.BoolValue{Value: false},
			AllowRemoteFsZeroCopyReplication:               &wrappers.BoolValue{Value: false},
			MergeWithTtlTimeout:                            &wrappers.Int64Value{Value: 100005},
			MergeWithRecompressionTtlTimeout:               &wrappers.Int64Value{Value: 100006},
			MaxPartsInTotal:                                &wrappers.Int64Value{Value: 100007},
			MaxNumberOfMergesWithTtlInPool:                 &wrappers.Int64Value{Value: 1},
			CleanupDelayPeriod:                             &wrappers.Int64Value{Value: 120},
			NumberOfFreeEntriesInPoolToExecuteMutation:     &wrappers.Int64Value{Value: 30},
			MaxAvgPartSizeForTooManyParts:                  &wrappers.Int64Value{Value: 100009},
			MinAgeToForceMergeSeconds:                      &wrappers.Int64Value{Value: 100010},
			MinAgeToForceMergeOnPartitionOnly:              &wrappers.BoolValue{Value: false},
			MergeSelectingSleepMs:                          &wrappers.Int64Value{Value: 5001},
			MergeMaxBlockSize:                              &wrappers.Int64Value{Value: 5001},
			CheckSampleColumnIsCorrect:                     &wrappers.BoolValue{Value: true},
			MaxMergeSelectingSleepMs:                       &wrappers.Int64Value{Value: 50001},
			MaxCleanupDelayPeriod:                          &wrappers.Int64Value{Value: 201},
		},
		Kafka: &cfg.ClickhouseConfig_Kafka{
			SecurityProtocol: cfg.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_PLAINTEXT,
			SaslMechanism:    cfg.ClickhouseConfig_Kafka_SASL_MECHANISM_GSSAPI,
			SaslUsername:     "user1",
			SaslPassword:     "pass1",
			Debug:            cfg.ClickhouseConfig_Kafka_DEBUG_GENERIC,
			AutoOffsetReset:  cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_SMALLEST,
		},
		KafkaTopics: []*cfg.ClickhouseConfig_KafkaTopic{
			{
				Name: "topic1",
				Settings: &cfg.ClickhouseConfig_Kafka{
					SecurityProtocol:                 cfg.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_SSL,
					SaslMechanism:                    cfg.ClickhouseConfig_Kafka_SASL_MECHANISM_SCRAM_SHA_256,
					SaslUsername:                     "user2",
					SaslPassword:                     "pass21",
					EnableSslCertificateVerification: &wrappers.BoolValue{Value: false},
					MaxPollIntervalMs:                &wrappers.Int64Value{Value: 50001},
					SessionTimeoutMs:                 &wrappers.Int64Value{Value: 50002},
					Debug:                            cfg.ClickhouseConfig_Kafka_DEBUG_BROKER,
					AutoOffsetReset:                  cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_EARLIEST,
				},
			},
			{
				Name: "topic2",
				Settings: &cfg.ClickhouseConfig_Kafka{
					SecurityProtocol:                 cfg.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_PLAINTEXT,
					SaslMechanism:                    cfg.ClickhouseConfig_Kafka_SASL_MECHANISM_PLAIN,
					SaslUsername:                     "user2",
					SaslPassword:                     "pass22",
					EnableSslCertificateVerification: &wrappers.BoolValue{Value: true},
					Debug:                            cfg.ClickhouseConfig_Kafka_DEBUG_TOPIC,
					AutoOffsetReset:                  cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_BEGINNING,
				},
			},
		},
		Rabbitmq: &cfg.ClickhouseConfig_Rabbitmq{
			Username: "rabbit_user",
			Password: "rabbit_pass",
			Vhost:    "old_clickhouse",
		},
		Compression: []*cfg.ClickhouseConfig_Compression{
			{
				Method:           cfg.ClickhouseConfig_Compression_LZ4,
				MinPartSize:      1024,
				MinPartSizeRatio: 0.5,
			},
		},
		GraphiteRollup: []*cfg.ClickhouseConfig_GraphiteRollup{
			{
				Name: "rollup1",
				Patterns: []*cfg.ClickhouseConfig_GraphiteRollup_Pattern{
					{
						Regexp:   "abc",
						Function: "func1",
						Retention: []*cfg.ClickhouseConfig_GraphiteRollup_Pattern_Retention{
							{
								Age:       1000,
								Precision: 3,
							},
						},
					},
				},
			},
		},
		QueryMaskingRules: []*cfg.ClickhouseConfig_QueryMaskingRule{
			{
				Name:    "name1",
				Regexp:  "regexp1",
				Replace: "replace1",
			},
		},
		QueryCache: &cfg.ClickhouseConfig_QueryCache{
			MaxSizeInBytes:      &wrappers.Int64Value{Value: 1073741820},
			MaxEntries:          &wrappers.Int64Value{Value: 1020},
			MaxEntrySizeInBytes: &wrappers.Int64Value{Value: 1048570},
			MaxEntrySizeInRows:  &wrappers.Int64Value{Value: 20000000},
		},
		JdbcBridge: &cfg.ClickhouseConfig_JdbcBridge{
			Host: "127.0.0.2",
			Port: &wrappers.Int64Value{Value: 8999},
		},
		LogLevel:               cfg.ClickhouseConfig_TRACE,
		MaxConnections:         &wrappers.Int64Value{Value: 512},
		MaxConcurrentQueries:   &wrappers.Int64Value{Value: 100},
		KeepAliveTimeout:       &wrappers.Int64Value{Value: 123000},
		UncompressedCacheSize:  &wrappers.Int64Value{Value: 8096},
		MarkCacheSize:          &wrappers.Int64Value{Value: 8096},
		MaxTableSizeToDrop:     &wrappers.Int64Value{Value: 1024},
		MaxPartitionSizeToDrop: &wrappers.Int64Value{Value: 1024},
		Timezone:               "UTC",
		// disabled in old resource, extensions will be supported in new resource
		// GeobaseUri:                                "",
		// GeobaseEnabled:                            &wrappers.BoolValue{Value: false},
		QueryLogRetentionSize:                     &wrappers.Int64Value{Value: 1001},
		QueryLogRetentionTime:                     &wrappers.Int64Value{Value: 86400000},
		QueryThreadLogEnabled:                     &wrappers.BoolValue{Value: true},
		QueryThreadLogRetentionSize:               &wrappers.Int64Value{Value: 1002},
		QueryThreadLogRetentionTime:               &wrappers.Int64Value{Value: 86400000},
		PartLogRetentionSize:                      &wrappers.Int64Value{Value: 1003},
		PartLogRetentionTime:                      &wrappers.Int64Value{Value: 86400000},
		MetricLogEnabled:                          &wrappers.BoolValue{Value: true},
		MetricLogRetentionSize:                    &wrappers.Int64Value{Value: 1004},
		MetricLogRetentionTime:                    &wrappers.Int64Value{Value: 86400000},
		TraceLogEnabled:                           &wrappers.BoolValue{Value: true},
		TraceLogRetentionSize:                     &wrappers.Int64Value{Value: 1005},
		TraceLogRetentionTime:                     &wrappers.Int64Value{Value: 86400000},
		TextLogEnabled:                            &wrappers.BoolValue{Value: true},
		TextLogRetentionSize:                      &wrappers.Int64Value{Value: 1006},
		TextLogRetentionTime:                      &wrappers.Int64Value{Value: 86400000},
		OpentelemetrySpanLogEnabled:               &wrappers.BoolValue{Value: true},
		OpentelemetrySpanLogRetentionSize:         &wrappers.Int64Value{Value: 1007},
		OpentelemetrySpanLogRetentionTime:         &wrappers.Int64Value{Value: 86400000},
		QueryViewsLogEnabled:                      &wrappers.BoolValue{Value: true},
		QueryViewsLogRetentionSize:                &wrappers.Int64Value{Value: 1008},
		QueryViewsLogRetentionTime:                &wrappers.Int64Value{Value: 86400000},
		AsynchronousMetricLogEnabled:              &wrappers.BoolValue{Value: true},
		AsynchronousMetricLogRetentionSize:        &wrappers.Int64Value{Value: 1009},
		AsynchronousMetricLogRetentionTime:        &wrappers.Int64Value{Value: 86400000},
		SessionLogEnabled:                         &wrappers.BoolValue{Value: true},
		SessionLogRetentionSize:                   &wrappers.Int64Value{Value: 1010},
		SessionLogRetentionTime:                   &wrappers.Int64Value{Value: 86400000},
		ZookeeperLogEnabled:                       &wrappers.BoolValue{Value: true},
		ZookeeperLogRetentionSize:                 &wrappers.Int64Value{Value: 1011},
		ZookeeperLogRetentionTime:                 &wrappers.Int64Value{Value: 86400000},
		AsynchronousInsertLogEnabled:              &wrappers.BoolValue{Value: true},
		AsynchronousInsertLogRetentionSize:        &wrappers.Int64Value{Value: 1012},
		AsynchronousInsertLogRetentionTime:        &wrappers.Int64Value{Value: 86400000},
		TextLogLevel:                              cfg.ClickhouseConfig_WARNING,
		BackgroundPoolSize:                        &wrappers.Int64Value{Value: 16},
		BackgroundSchedulePoolSize:                &wrappers.Int64Value{Value: 32},
		BackgroundFetchesPoolSize:                 &wrappers.Int64Value{Value: 8},
		BackgroundMovePoolSize:                    &wrappers.Int64Value{Value: 8},
		BackgroundDistributedSchedulePoolSize:     &wrappers.Int64Value{Value: 8},
		BackgroundBufferFlushSchedulePoolSize:     &wrappers.Int64Value{Value: 8},
		BackgroundCommonPoolSize:                  &wrappers.Int64Value{Value: 8},
		BackgroundMessageBrokerSchedulePoolSize:   &wrappers.Int64Value{Value: 9},
		BackgroundMergesMutationsConcurrencyRatio: &wrappers.Int64Value{Value: 3},
		DefaultDatabase:                           &wrappers.StringValue{Value: "default_db"},
		TotalMemoryProfilerStep:                   &wrappers.Int64Value{Value: 4194304},
		DictionariesLazyLoad:                      &wrappers.BoolValue{Value: true},
	}

	configForSecondStep := &cfg.ClickhouseConfig{
		MergeTree: &cfg.ClickhouseConfig_MergeTree{
			ReplicatedDeduplicationWindow:                  &wrappers.Int64Value{Value: 100},
			ReplicatedDeduplicationWindowSeconds:           &wrappers.Int64Value{Value: 604800},
			PartsToDelayInsert:                             &wrappers.Int64Value{Value: 150},
			PartsToThrowInsert:                             &wrappers.Int64Value{Value: 12000},
			InactivePartsToDelayInsert:                     &wrappers.Int64Value{Value: 102},
			InactivePartsToThrowInsert:                     &wrappers.Int64Value{Value: 120},
			MaxReplicatedMergesInQueue:                     &wrappers.Int64Value{Value: 16},
			NumberOfFreeEntriesInPoolToLowerMaxSizeOfMerge: &wrappers.Int64Value{Value: 8},
			MaxBytesToMergeAtMinSpaceInPool:                &wrappers.Int64Value{Value: 1048576},
			MaxBytesToMergeAtMaxSpaceInPool:                &wrappers.Int64Value{Value: 16106127301},
			MinBytesForWidePart:                            &wrappers.Int64Value{Value: 512},
			MinRowsForWidePart:                             &wrappers.Int64Value{Value: 16},
			TtlOnlyDropParts:                               &wrappers.BoolValue{Value: true},
			AllowRemoteFsZeroCopyReplication:               &wrappers.BoolValue{Value: true},
			MergeWithTtlTimeout:                            &wrappers.Int64Value{Value: 200010},
			MergeWithRecompressionTtlTimeout:               &wrappers.Int64Value{Value: 200012},
			MaxPartsInTotal:                                &wrappers.Int64Value{Value: 200014},
			MaxNumberOfMergesWithTtlInPool:                 &wrappers.Int64Value{Value: 2},
			CleanupDelayPeriod:                             &wrappers.Int64Value{Value: 240},
			NumberOfFreeEntriesInPoolToExecuteMutation:     &wrappers.Int64Value{Value: 40},
			MaxAvgPartSizeForTooManyParts:                  &wrappers.Int64Value{Value: 200018},
			MinAgeToForceMergeSeconds:                      &wrappers.Int64Value{Value: 200020},
			MinAgeToForceMergeOnPartitionOnly:              &wrappers.BoolValue{Value: true},
			MergeSelectingSleepMs:                          &wrappers.Int64Value{Value: 5002},
			MergeMaxBlockSize:                              &wrappers.Int64Value{Value: 5002},
			CheckSampleColumnIsCorrect:                     &wrappers.BoolValue{Value: false},
			MaxMergeSelectingSleepMs:                       &wrappers.Int64Value{Value: 100001},
			MaxCleanupDelayPeriod:                          &wrappers.Int64Value{Value: 401},
		},
		Kafka: &cfg.ClickhouseConfig_Kafka{
			SecurityProtocol: cfg.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_PLAINTEXT,
			SaslMechanism:    cfg.ClickhouseConfig_Kafka_SASL_MECHANISM_GSSAPI,
			SaslUsername:     "user1",
			SaslPassword:     "pass1",
			Debug:            cfg.ClickhouseConfig_Kafka_DEBUG_METADATA,
			AutoOffsetReset:  cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_LARGEST,
		},
		KafkaTopics: []*cfg.ClickhouseConfig_KafkaTopic{
			{
				Name: "topic1",
				Settings: &cfg.ClickhouseConfig_Kafka{
					SecurityProtocol:                 cfg.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_SSL,
					SaslMechanism:                    cfg.ClickhouseConfig_Kafka_SASL_MECHANISM_SCRAM_SHA_256,
					SaslUsername:                     "user2",
					SaslPassword:                     "pass21",
					EnableSslCertificateVerification: &wrappers.BoolValue{Value: true},
					MaxPollIntervalMs:                &wrappers.Int64Value{Value: 60001},
					SessionTimeoutMs:                 &wrappers.Int64Value{Value: 60002},
					Debug:                            cfg.ClickhouseConfig_Kafka_DEBUG_FEATURE,
					AutoOffsetReset:                  cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_LATEST,
				},
			},
			{
				Name: "topic2",
				Settings: &cfg.ClickhouseConfig_Kafka{
					SecurityProtocol:                 cfg.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_PLAINTEXT,
					SaslMechanism:                    cfg.ClickhouseConfig_Kafka_SASL_MECHANISM_PLAIN,
					SaslUsername:                     "user2",
					SaslPassword:                     "pass22",
					EnableSslCertificateVerification: &wrappers.BoolValue{Value: false},
					Debug:                            cfg.ClickhouseConfig_Kafka_DEBUG_QUEUE,
					AutoOffsetReset:                  cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_END,
				},
			},
			{
				Name: "topic3",
				Settings: &cfg.ClickhouseConfig_Kafka{
					SecurityProtocol: cfg.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_SASL_PLAINTEXT,
					SaslMechanism:    cfg.ClickhouseConfig_Kafka_SASL_MECHANISM_SCRAM_SHA_512,
					SaslUsername:     "user3",
					SaslPassword:     "pass23",
					Debug:            cfg.ClickhouseConfig_Kafka_DEBUG_MSG,
					AutoOffsetReset:  cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_ERROR,
				},
			},
		},
		Rabbitmq: &cfg.ClickhouseConfig_Rabbitmq{
			Username: "rabbit_user",
			Password: "rabbit_pass2",
			Vhost:    "clickhouse",
		},
		Compression: []*cfg.ClickhouseConfig_Compression{
			{
				Method:           cfg.ClickhouseConfig_Compression_LZ4,
				MinPartSize:      2024,
				MinPartSizeRatio: 0.3,
			},
			{
				Method:           cfg.ClickhouseConfig_Compression_ZSTD,
				MinPartSize:      4048,
				MinPartSizeRatio: 0.77,
				Level:            &wrappers.Int64Value{Value: 3},
			},
		},
		GraphiteRollup: []*cfg.ClickhouseConfig_GraphiteRollup{
			{
				Name: "rollup1",
				Patterns: []*cfg.ClickhouseConfig_GraphiteRollup_Pattern{
					{
						Regexp:   "abc",
						Function: "func1",
						Retention: []*cfg.ClickhouseConfig_GraphiteRollup_Pattern_Retention{
							{
								Age:       1000,
								Precision: 3,
							},
						},
					},
				},
			},
			{
				Name: "rollup2",
				Patterns: []*cfg.ClickhouseConfig_GraphiteRollup_Pattern{
					{
						Regexp:   "abc",
						Function: "func3",
						Retention: []*cfg.ClickhouseConfig_GraphiteRollup_Pattern_Retention{
							{
								Age:       3000,
								Precision: 7,
							},
						},
					},
				},
			},
		},
		QueryMaskingRules: []*cfg.ClickhouseConfig_QueryMaskingRule{
			{
				Name:    "name11",
				Regexp:  "regexp11",
				Replace: "replace11",
			},
			{
				Regexp: "regexp22",
			},
		},
		QueryCache: &cfg.ClickhouseConfig_QueryCache{
			MaxSizeInBytes:      &wrappers.Int64Value{Value: 2073741820},
			MaxEntries:          &wrappers.Int64Value{Value: 2020},
			MaxEntrySizeInBytes: &wrappers.Int64Value{Value: 2048570},
			MaxEntrySizeInRows:  &wrappers.Int64Value{Value: 30000000},
		},
		JdbcBridge: &cfg.ClickhouseConfig_JdbcBridge{
			Host: "127.0.0.3",
			Port: &wrappers.Int64Value{Value: 8998},
		},
		LogLevel:               cfg.ClickhouseConfig_WARNING,
		MaxConnections:         &wrappers.Int64Value{Value: 1024},
		MaxConcurrentQueries:   &wrappers.Int64Value{Value: 200},
		KeepAliveTimeout:       &wrappers.Int64Value{Value: 246000},
		UncompressedCacheSize:  &wrappers.Int64Value{Value: 16192},
		MarkCacheSize:          &wrappers.Int64Value{Value: 16192},
		MaxTableSizeToDrop:     &wrappers.Int64Value{Value: 2048},
		MaxPartitionSizeToDrop: &wrappers.Int64Value{Value: 2048},
		Timezone:               "UTC",
		// disabled in old resource, extensions will be supported in new resource
		// GeobaseUri:                                "",
		// GeobaseEnabled:                            &wrappers.BoolValue{Value: true},
		QueryLogRetentionSize:                     &wrappers.Int64Value{Value: 2001},
		QueryLogRetentionTime:                     &wrappers.Int64Value{Value: 86400000},
		QueryThreadLogEnabled:                     &wrappers.BoolValue{Value: true},
		QueryThreadLogRetentionSize:               &wrappers.Int64Value{Value: 2002},
		QueryThreadLogRetentionTime:               &wrappers.Int64Value{Value: 86400000},
		PartLogRetentionSize:                      &wrappers.Int64Value{Value: 2003},
		PartLogRetentionTime:                      &wrappers.Int64Value{Value: 86400000},
		MetricLogEnabled:                          &wrappers.BoolValue{Value: true},
		MetricLogRetentionSize:                    &wrappers.Int64Value{Value: 2004},
		MetricLogRetentionTime:                    &wrappers.Int64Value{Value: 86400000},
		TraceLogEnabled:                           &wrappers.BoolValue{Value: true},
		TraceLogRetentionSize:                     &wrappers.Int64Value{Value: 2005},
		TraceLogRetentionTime:                     &wrappers.Int64Value{Value: 86400000},
		TextLogEnabled:                            &wrappers.BoolValue{Value: true},
		TextLogRetentionSize:                      &wrappers.Int64Value{Value: 2006},
		TextLogRetentionTime:                      &wrappers.Int64Value{Value: 86400000},
		OpentelemetrySpanLogEnabled:               &wrappers.BoolValue{Value: true},
		OpentelemetrySpanLogRetentionSize:         &wrappers.Int64Value{Value: 2007},
		OpentelemetrySpanLogRetentionTime:         &wrappers.Int64Value{Value: 86400000},
		QueryViewsLogEnabled:                      &wrappers.BoolValue{Value: true},
		QueryViewsLogRetentionSize:                &wrappers.Int64Value{Value: 2008},
		QueryViewsLogRetentionTime:                &wrappers.Int64Value{Value: 86400000},
		AsynchronousMetricLogEnabled:              &wrappers.BoolValue{Value: true},
		AsynchronousMetricLogRetentionSize:        &wrappers.Int64Value{Value: 2009},
		AsynchronousMetricLogRetentionTime:        &wrappers.Int64Value{Value: 86400000},
		SessionLogEnabled:                         &wrappers.BoolValue{Value: true},
		SessionLogRetentionSize:                   &wrappers.Int64Value{Value: 2010},
		SessionLogRetentionTime:                   &wrappers.Int64Value{Value: 86400000},
		ZookeeperLogEnabled:                       &wrappers.BoolValue{Value: true},
		ZookeeperLogRetentionSize:                 &wrappers.Int64Value{Value: 2011},
		ZookeeperLogRetentionTime:                 &wrappers.Int64Value{Value: 86400000},
		AsynchronousInsertLogEnabled:              &wrappers.BoolValue{Value: true},
		AsynchronousInsertLogRetentionSize:        &wrappers.Int64Value{Value: 2012},
		AsynchronousInsertLogRetentionTime:        &wrappers.Int64Value{Value: 86400000},
		TextLogLevel:                              cfg.ClickhouseConfig_ERROR,
		BackgroundPoolSize:                        &wrappers.Int64Value{Value: 32},
		BackgroundSchedulePoolSize:                &wrappers.Int64Value{Value: 64},
		BackgroundFetchesPoolSize:                 &wrappers.Int64Value{Value: 16},
		BackgroundMovePoolSize:                    &wrappers.Int64Value{Value: 16},
		BackgroundDistributedSchedulePoolSize:     &wrappers.Int64Value{Value: 16},
		BackgroundBufferFlushSchedulePoolSize:     &wrappers.Int64Value{Value: 16},
		BackgroundCommonPoolSize:                  &wrappers.Int64Value{Value: 16},
		BackgroundMessageBrokerSchedulePoolSize:   &wrappers.Int64Value{Value: 17},
		BackgroundMergesMutationsConcurrencyRatio: &wrappers.Int64Value{Value: 4},
		DefaultDatabase:                           &wrappers.StringValue{Value: "new_default"},
		TotalMemoryProfilerStep:                   &wrappers.Int64Value{Value: 4194303},
		DictionariesLazyLoad:                      &wrappers.BoolValue{Value: false},
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckMDBClickHouseClusterDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccMDBClickHouseClusterConfig(chName, bucketName, "step 1", rInt, chVersion, configForFirstStep),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceFoo, "version", chVersion),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.log_level", "TRACE"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_connections", "512"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_concurrent_queries", "100"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.keep_alive_timeout", "123000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.uncompressed_cache_size", "8096"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.mark_cache_size", "8096"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_table_size_to_drop", "1024"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_partition_size_to_drop", "1024"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.timezone", "UTC"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_log_retention_size", "1001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_thread_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_thread_log_retention_size", "1002"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_thread_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.part_log_retention_size", "1003"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.part_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.metric_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.metric_log_retention_size", "1004"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.metric_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.trace_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.trace_log_retention_size", "1005"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.trace_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_retention_size", "1006"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.opentelemetry_span_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.opentelemetry_span_log_retention_size", "1007"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.opentelemetry_span_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_views_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_views_log_retention_size", "1008"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_views_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_metric_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_metric_log_retention_size", "1009"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_metric_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.session_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.session_log_retention_size", "1010"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.session_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.zookeeper_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.zookeeper_log_retention_size", "1011"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.zookeeper_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_insert_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_insert_log_retention_size", "1012"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_insert_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_level", "WARNING"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_pool_size", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_schedule_pool_size", "32"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_fetches_pool_size", "8"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_move_pool_size", "8"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_distributed_schedule_pool_size", "8"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_buffer_flush_schedule_pool_size", "8"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_common_pool_size", "8"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_message_broker_schedule_pool_size", "9"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_merges_mutations_concurrency_ratio", "3"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.default_database", "default_db"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.total_memory_profiler_step", "4194304"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.dictionaries_lazy_load", "true"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.replicated_deduplication_window", "1000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.replicated_deduplication_window_seconds", "1000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.parts_to_delay_insert", "110001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.parts_to_throw_insert", "11001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.inactive_parts_to_delay_insert", "101"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.inactive_parts_to_throw_insert", "110"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_replicated_merges_in_queue", "11000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.number_of_free_entries_in_pool_to_lower_max_size_of_merge", "15"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_bytes_to_merge_at_min_space_in_pool", "11000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_bytes_to_merge_at_max_space_in_pool", "16106127300"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_bytes_for_wide_part", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_rows_for_wide_part", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.ttl_only_drop_parts", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.allow_remote_fs_zero_copy_replication", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_with_ttl_timeout", "100005"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_with_recompression_ttl_timeout", "100006"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_parts_in_total", "100007"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_number_of_merges_with_ttl_in_pool", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.cleanup_delay_period", "120"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.number_of_free_entries_in_pool_to_execute_mutation", "30"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_avg_part_size_for_too_many_parts", "100009"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_age_to_force_merge_seconds", "100010"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_age_to_force_merge_on_partition_only", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_selecting_sleep_ms", "5001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_max_block_size", "5001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.check_sample_column_is_correct", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_merge_selecting_sleep_ms", "50001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_cleanup_delay_period", "201"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.security_protocol", "SECURITY_PROTOCOL_PLAINTEXT"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.sasl_mechanism", "SASL_MECHANISM_GSSAPI"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.sasl_username", "user1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.sasl_password", "pass1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.debug", "DEBUG_GENERIC"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.auto_offset_reset", "AUTO_OFFSET_RESET_SMALLEST"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.#", "2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.name", "topic1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.security_protocol", "SECURITY_PROTOCOL_SSL"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.sasl_mechanism", "SASL_MECHANISM_SCRAM_SHA_256"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.sasl_username", "user2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.sasl_password", "pass21"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.enable_ssl_certificate_verification", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.max_poll_interval_ms", "50001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.session_timeout_ms", "50002"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.debug", "DEBUG_BROKER"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.auto_offset_reset", "AUTO_OFFSET_RESET_EARLIEST"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.name", "topic2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.security_protocol", "SECURITY_PROTOCOL_PLAINTEXT"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.sasl_mechanism", "SASL_MECHANISM_PLAIN"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.sasl_username", "user2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.sasl_password", "pass22"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.enable_ssl_certificate_verification", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.max_poll_interval_ms", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.session_timeout_ms", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.debug", "DEBUG_TOPIC"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.auto_offset_reset", "AUTO_OFFSET_RESET_BEGINNING"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.rabbitmq.0.username", "rabbit_user"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.rabbitmq.0.password", "rabbit_pass"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.rabbitmq.0.vhost", "old_clickhouse"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.graphite_rollup.#", "1"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.#", "1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.0.name", "name1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.0.regexp", "regexp1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.0.replace", "replace1"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_size_in_bytes", "1073741820"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_entries", "1020"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_entry_size_in_bytes", "1048570"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_entry_size_in_rows", "20000000"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.jdbc_bridge.0.host", "127.0.0.2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.jdbc_bridge.0.port", "8999"),

					statecheck.CheckCreatedAtAttr(chResourceFoo)),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
			{
				Config: testAccMDBClickHouseClusterConfig(chName, bucketName, "step 2", rInt, chVersion, configForSecondStep),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttr(chResourceFoo, "name", chName),
					resource.TestCheckResourceAttr(chResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(chResourceFoo, "version", chVersion),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.log_level", "WARNING"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_connections", "1024"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_concurrent_queries", "200"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.keep_alive_timeout", "246000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.uncompressed_cache_size", "16192"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.mark_cache_size", "16192"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_table_size_to_drop", "2048"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.max_partition_size_to_drop", "2048"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.timezone", "UTC"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_log_retention_size", "2001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_thread_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_thread_log_retention_size", "2002"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_thread_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.part_log_retention_size", "2003"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.part_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.metric_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.metric_log_retention_size", "2004"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.metric_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.trace_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.trace_log_retention_size", "2005"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.trace_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_retention_size", "2006"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.opentelemetry_span_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.opentelemetry_span_log_retention_size", "2007"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.opentelemetry_span_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_views_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_views_log_retention_size", "2008"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_views_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_metric_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_metric_log_retention_size", "2009"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_metric_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.session_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.session_log_retention_size", "2010"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.session_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.zookeeper_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.zookeeper_log_retention_size", "2011"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.zookeeper_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_insert_log_enabled", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_insert_log_retention_size", "2012"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.asynchronous_insert_log_retention_time", "86400000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.text_log_level", "ERROR"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_pool_size", "32"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_schedule_pool_size", "64"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_fetches_pool_size", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_move_pool_size", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_distributed_schedule_pool_size", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_buffer_flush_schedule_pool_size", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_common_pool_size", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_message_broker_schedule_pool_size", "17"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.background_merges_mutations_concurrency_ratio", "4"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.default_database", "new_default"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.total_memory_profiler_step", "4194303"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.dictionaries_lazy_load", "false"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.replicated_deduplication_window", "100"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.replicated_deduplication_window_seconds", "604800"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.parts_to_delay_insert", "150"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.parts_to_throw_insert", "12000"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.inactive_parts_to_delay_insert", "102"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.inactive_parts_to_throw_insert", "120"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_replicated_merges_in_queue", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.number_of_free_entries_in_pool_to_lower_max_size_of_merge", "8"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_bytes_to_merge_at_min_space_in_pool", "1048576"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_bytes_to_merge_at_max_space_in_pool", "16106127301"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_bytes_for_wide_part", "512"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_rows_for_wide_part", "16"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.ttl_only_drop_parts", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.allow_remote_fs_zero_copy_replication", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_with_ttl_timeout", "200010"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_with_recompression_ttl_timeout", "200012"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_parts_in_total", "200014"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_number_of_merges_with_ttl_in_pool", "2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.cleanup_delay_period", "240"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.number_of_free_entries_in_pool_to_execute_mutation", "40"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_avg_part_size_for_too_many_parts", "200018"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_age_to_force_merge_seconds", "200020"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.min_age_to_force_merge_on_partition_only", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_selecting_sleep_ms", "5002"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.merge_max_block_size", "5002"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.check_sample_column_is_correct", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_merge_selecting_sleep_ms", "100001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.merge_tree.0.max_cleanup_delay_period", "401"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.security_protocol", "SECURITY_PROTOCOL_PLAINTEXT"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.sasl_mechanism", "SASL_MECHANISM_GSSAPI"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.sasl_username", "user1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.sasl_password", "pass1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.debug", "DEBUG_METADATA"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka.0.auto_offset_reset", "AUTO_OFFSET_RESET_LARGEST"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.#", "3"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.name", "topic1"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.security_protocol", "SECURITY_PROTOCOL_SSL"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.sasl_mechanism", "SASL_MECHANISM_SCRAM_SHA_256"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.sasl_username", "user2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.sasl_password", "pass21"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.enable_ssl_certificate_verification", "true"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.max_poll_interval_ms", "60001"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.session_timeout_ms", "60002"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.debug", "DEBUG_FEATURE"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.0.settings.0.auto_offset_reset", "AUTO_OFFSET_RESET_LATEST"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.name", "topic2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.security_protocol", "SECURITY_PROTOCOL_PLAINTEXT"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.sasl_mechanism", "SASL_MECHANISM_PLAIN"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.sasl_username", "user2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.sasl_password", "pass22"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.enable_ssl_certificate_verification", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.max_poll_interval_ms", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.session_timeout_ms", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.debug", "DEBUG_QUEUE"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.1.settings.0.auto_offset_reset", "AUTO_OFFSET_RESET_END"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.name", "topic3"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.security_protocol", "SECURITY_PROTOCOL_SASL_PLAINTEXT"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.sasl_mechanism", "SASL_MECHANISM_SCRAM_SHA_512"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.sasl_username", "user3"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.sasl_password", "pass23"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.enable_ssl_certificate_verification", "false"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.max_poll_interval_ms", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.session_timeout_ms", "0"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.debug", "DEBUG_MSG"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.kafka_topic.2.settings.0.auto_offset_reset", "AUTO_OFFSET_RESET_ERROR"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.rabbitmq.0.username", "rabbit_user"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.rabbitmq.0.password", "rabbit_pass2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.rabbitmq.0.vhost", "clickhouse"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.compression.#", "2"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.#", "2"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.0.name", "name11"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.0.regexp", "regexp11"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.0.replace", "replace11"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_masking_rules.1.regexp", "regexp22"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_size_in_bytes", "2073741820"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_entries", "2020"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_entry_size_in_bytes", "2048570"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.query_cache.0.max_entry_size_in_rows", "30000000"),

					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.jdbc_bridge.0.host", "127.0.0.3"),
					resource.TestCheckResourceAttr(chResourceFoo, "clickhouse.0.config.0.jdbc_bridge.0.port", "8998"),

					statecheck.CheckCreatedAtAttr(chResourceFoo)),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
		},
	})
}

func TestAccMDBClickHouseCluster_EncryptedDisk(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r clickhouse.Cluster
	chName := acctest.RandomWithPrefix("tf-clickhouse-disk-encryption-create")
	bucketName := acctest.RandomWithPrefix("tf-test-clickhouse-disk-encryption")
	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBClickHouseClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			// Create ClickHouse Cluster with disk encryption
			{
				Config: testAccMDBClickHouseClusterDiskEncrypted(chName, bucketName, "Encrypted cluster", rInt, chVersion),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBClickHouseClusterExists(chResourceFoo, &r, 1),
					resource.TestCheckResourceAttrSet(chResourceFoo, "disk_encryption_key_id"),
				),
			},
			mdbClickHouseClusterImportStep(chResourceFoo),
		},
	})
}

func (suite testSuite) testAccCheckMDBClickHouseClusterDestroy(s *terraform.State) error {
	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return configErr
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != chResourceType {
			continue
		}

		_, err := clickhousesdk.NewClusterClient(config.SDK).Get(context.Background(), &clickhouse.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})

		if err == nil {
			return fmt.Errorf("ClickHouse Cluster still exists")
		}
	}

	return nil
}

func (suite testSuite) testAccCheckMDBClickHouseClusterExists(n string, r *clickhouse.Cluster, hosts int) resource.TestCheckFunc {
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

		found, err := clickhousesdk.NewClusterClient(config.SDK).Get(context.Background(), &clickhouse.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("ClickHouse Cluster not found")
		}

		*r = *found

		resp, err := clickhousesdk.NewClusterClient(config.SDK).ListHosts(context.Background(), &clickhouse.ListClusterHostsRequest{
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

func testAccCheckMDBClickHouseClusterHasResources(r *clickhouse.Cluster, resourcePresetID string, diskType string, diskSize int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := r.Config.Clickhouse.Resources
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

func (suite testSuite) testAccCheckMDBClickHouseClusterHasShards(r *clickhouse.Cluster, shards []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := clickhousesdk.NewClusterClient(config.SDK).ListShards(context.Background(), &clickhouse.ListClusterShardsRequest{
			ClusterId: r.Id,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}

		if len(resp.Shards) != len(shards) {
			return fmt.Errorf("Expected %d shards, got %d", len(shards), len(resp.Shards))
		}
		for _, s := range shards {
			found := false
			for _, rs := range resp.Shards {
				if s == rs.Name {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("Shard '%s' not found", s)
			}
		}
		return nil
	}
}

func (suite testSuite) testAccCheckMDBClickHouseClusterHasShardGroups(r *clickhouse.Cluster, shardGroups map[string][]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := clickhousesdk.NewClusterClient(config.SDK).ListShardGroups(context.Background(), &clickhouse.ListClusterShardGroupsRequest{
			ClusterId: r.Id,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}

		if len(resp.ShardGroups) != len(shardGroups) {
			return fmt.Errorf("Expected %d shard groups, got %d", len(shardGroups), len(resp.ShardGroups))
		}
		for name, shards := range shardGroups {
			found := false
			for _, rs := range resp.ShardGroups {
				if name == rs.Name {
					found = true
					if !reflect.DeepEqual(shards, rs.ShardNames) {
						return fmt.Errorf("Shards in group %s not match, expexted %s, got %s", name, fmt.Sprint(shards), fmt.Sprint(rs.ShardNames))
					}
				}
			}
			if !found {
				return fmt.Errorf("Shard group '%s' not found", s)
			}
		}
		return nil
	}
}

func testAccCheckMDBClickHouseZooKeeperSubclusterHasResources(r *clickhouse.Cluster, resourcePresetID string, diskType string, diskSize int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := r.Config.Zookeeper.Resources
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

func (suite testSuite) testAccCheckMDBClickHouseClusterHasUsers(r string, perms map[string][]string, settings map[string]map[string]interface{},
	quotas map[string][]map[string]interface{}) resource.TestCheckFunc {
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

		resp, err := clickhousesdk.NewUserClient(config.SDK).List(context.Background(), &clickhouse.ListUsersRequest{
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

			ss, ok := settings[u.Name]
			if !ok {
				ss = map[string]interface{}{}
			}

			flatSettings := svc_clickhouse.FlattenClickHouseUserSettings(u.Settings)
			for key, setting := range flatSettings {
				s, ok := ss[key]
				if !ok {
					switch setting.(type) {
					case int:
						s = 0
					case bool:
						s = false
					case string:
						s = "unspecified"
					case []interface{}:
						s = []interface{}{}
					default:
						return fmt.Errorf("User %s has unexpected setting '%s'='%v'", u.Name, key, setting)
					}
				}
				if fmt.Sprintf("%v", s) != fmt.Sprintf("%v", setting) {
					return fmt.Errorf("User %s has incorrect setting '%s'='%v', expected '%v'", u.Name, key, setting, s)
				}
				delete(ss, key)
			}

			if len(ss) != 0 {
				return fmt.Errorf("User %s has not expected settings %v", u.Name, ss)
			}

			qs, ok := quotas[u.Name]
			if !ok {
				qs = []map[string]interface{}{}
			}

			qsm := map[int]map[string]interface{}{}

			for _, q := range qs {
				duration, ok := q["interval_duration"].(int)
				if !ok {
					return fmt.Errorf("Wrong test: user %s has wrong quota test data %v", u.Name, q)
				}
				qsm[duration] = q
			}

			for _, quota := range u.Quotas {
				flatQuota := svc_clickhouse.FlattenClickHouseUserQuota(quota)
				duration := int(quota.IntervalDuration.Value)
				q, ok := qsm[duration]
				if !ok {
					return fmt.Errorf("User %s has unexpected quota %v", u.Name, quota)
				}
				if fmt.Sprintf("%v", q) != fmt.Sprintf("%v", flatQuota) {
					return fmt.Errorf("User %s has wrong quota %v, expected %v", u.Name, flatQuota, q)
				}
				delete(qsm, duration)
			}

			if len(qsm) != 0 {
				return fmt.Errorf("User %s has not expected quotas %v", u.Name, qsm)
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckMDBClickHouseClusterHasDatabases(r string, databases []string) resource.TestCheckFunc {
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

		resp, err := clickhousesdk.NewDatabaseClient(config.SDK).List(context.Background(), &clickhouse.ListDatabasesRequest{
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

func testAccCheckMDBClickHouseClusterContainsLabel(r *clickhouse.Cluster, key string, value string) resource.TestCheckFunc {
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

func (suite testSuite) testAccCheckMDBClickHouseClusterHasFormatSchemas(r string, targetSchemas map[string]map[string]string) resource.TestCheckFunc {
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

		resp, err := clickhousesdk.NewFormatSchemaClient(config.SDK).List(context.Background(), &clickhouse.ListFormatSchemasRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		formatSchemas := resp.FormatSchemas

		if len(formatSchemas) != len(targetSchemas) {
			return fmt.Errorf("expected %d format schemas, found %d", len(formatSchemas), len(targetSchemas))
		}

		for _, s := range formatSchemas {
			ts, ok := targetSchemas[s.Name]
			if !ok {
				return fmt.Errorf("unexpected format schema: %s", s.Name)
			}

			if s.Type.String() != ts["type"] {
				return fmt.Errorf("format schema %s has wrong type, %v. expected %v", s.Name, s.Type.String(), ts["type"])
			}

			if s.Uri != ts["uri"] {
				return fmt.Errorf("format schema %s has wrong uri, %v. expected %v", s.Name, s.Uri, ts["uri"])
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckMDBClickHouseClusterHasMlModels(r string, targetModels map[string]map[string]string) resource.TestCheckFunc {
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

		resp, err := clickhousesdk.NewMlModelClient(config.SDK).List(context.Background(), &clickhouse.ListMlModelsRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		mlModels := resp.MlModels

		if len(mlModels) != len(targetModels) {
			return fmt.Errorf("expected %d ml models, found %d", len(mlModels), len(targetModels))
		}

		for _, m := range mlModels {
			tm, ok := targetModels[m.Name]
			if !ok {
				return fmt.Errorf("unexpected ml model: %s", m.Name)
			}

			if m.Type.String() != tm["type"] {
				return fmt.Errorf("ml model %s has wrong type, %v. expected %v", m.Name, m.Type.String(), tm["type"])
			}

			if m.Uri != tm["uri"] {
				return fmt.Errorf("ml model %s has wrong uri, %v. expected %v", m.Name, m.Uri, tm["uri"])
			}
		}

		return nil
	}
}

const clickHouseMultiZoneVPCDependencies = clickHouseVPCDependencies + `
resource "yandex_vpc_subnet" "mdb-ch-test-subnet-a" {
  zone           = "ru-central1-a"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  v4_cidr_blocks = ["10.1.0.0/24"]
}
`

const clickHouseVPCDependencies = `
resource "yandex_vpc_network" "mdb-ch-test-net" {}

resource "yandex_vpc_subnet" "mdb-ch-test-subnet-d" {
  zone           = "ru-central1-d"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  v4_cidr_blocks = ["10.3.0.0/24"]
}

resource "yandex_vpc_security_group" "mdb-ch-test-sg-x" {
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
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

resource "yandex_vpc_security_group" "mdb-ch-test-sg-y" {
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  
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

func clickhouseObjectStorageDependencies(bucket string, randInt int) string {
	return iamfixtures.ServiceAccountWithStorageAdmin(randInt) + fmt.Sprintf(`
resource "yandex_storage_bucket" "tmp_bucket" {
  bucket = "%s"
  acl    = "public-read"

  access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
  secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

  force_destroy = true
}

resource "yandex_storage_object" "test_capnp" {
  bucket = yandex_storage_bucket.tmp_bucket.bucket

  access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
  secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

  key     = "test.capnp"
  content = "# This is a comment."

  acl = "public-read"

  depends_on = [
    yandex_storage_bucket.tmp_bucket
  ]
}

resource "yandex_storage_object" "test_capnp2" {
  bucket = yandex_storage_bucket.tmp_bucket.bucket

  access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
  secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

  key     = "test2.capnp"
  content = "# This is a comment."
}

resource "yandex_storage_object" "test_proto" {
  bucket = yandex_storage_bucket.tmp_bucket.bucket

  access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
  secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

  key     = "test.proto"
  content = "# This is a comment."
}

resource "yandex_storage_object" "test_ml_model" {
  bucket = yandex_storage_bucket.tmp_bucket.bucket

  access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
  secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

  key     = "model.bin"
  content_base64 = <<EOT
Q0JNMUgBAAAMAAAACAAMAAQACAAIAAAACAAAAEgAAAASAAAARmxhYnVmZmVyc01vZGVsX3YxAAA
AACoASAAEAAgADAAQABQAGAAcACAAJAAoACwAMAA0ADgAAAAAADwAQABEACoAAAABAAAAjAAAAI
AAAAB0AAAA1AAAAKQAAACQAAAAiAAAAEwAAAAwAAAAeAAAACQAAACEAAAAeAAAAAwAAABcAAAAc
AAAAAEAAAAAAAAAAADgPwAAAAACAAAAAAAAAAAAJEAAAAAAAAAkQAAAAAACAAAA2Ymd2ImdyL/Z
iZ3YiZ3IPwEAAAAAAAAAAQAAAAEAAAABAAAAAAAAAAEAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAA
AAAAAAAAAAQAAABAAAAAMABAAAAAEAAgADAAMAAAAAAAAAAAAAAAEAAAAAQAAAAAAAD8AAAAA
EOT
}
`, bucket)
}

func testAccMDBClickHouseClusterConfigMain(name, desc, environment string, deletionProtection bool, bucket string, randInt int, maintenanceWindow string) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo" {
  depends_on = [
    yandex_storage_object.test_ml_model
  ]

  name           = "%s"
  description    = "%s"
  environment    = "%s"
  version        = "%s"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"

  labels = {
    test_key = "test_value"
  }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
    settings {
      add_http_cors_header                               = true
      allow_ddl                                          = false
      compile                                            = false
      compile_expressions                                = false
      connect_timeout                                    = 42000
      count_distinct_implementation                      = "uniq_combined_64"
      distinct_overflow_mode                             = "unspecified"
      distributed_aggregation_memory_efficient           = false
      distributed_ddl_task_timeout                       = 0
      distributed_product_mode                           = "unspecified"
      empty_result_for_aggregation_by_empty_set          = false
      enable_http_compression                            = false
      fallback_to_stale_replicas_for_distributed_queries = false
      force_index_by_date                                = false
      force_primary_key                                  = false
      group_by_overflow_mode                             = "unspecified"
      group_by_two_level_threshold                       = 0
      group_by_two_level_threshold_bytes                 = 0
      http_connection_timeout                            = 0
      http_headers_progress_interval                     = 0
      http_receive_timeout                               = 0
      http_send_timeout                                  = 0
      input_format_defaults_for_omitted_fields           = false
	  input_format_null_as_default						 = false
	  input_format_with_names_use_header				 = false
      input_format_values_interpret_expressions          = false
      insert_quorum                                      = 0
      insert_quorum_timeout                              = 0
	  insert_quorum_parallel							 = false
      join_overflow_mode                                 = "unspecified"
	  join_algorithm									 = []
	  any_join_distinct_right_table_keys				 = false
      join_use_nulls                                     = false
      joined_subquery_requires_alias                     = false
      low_cardinality_allow_in_native_format             = false
      max_ast_depth                                      = 0
      max_ast_elements                                   = 0
      max_block_size                                     = 0
      max_bytes_before_external_group_by                 = 0
      max_bytes_before_external_sort                     = 0
      max_bytes_in_distinct                              = 0
      max_bytes_in_join                                  = 0
      max_bytes_in_set                                   = 0
      max_bytes_to_read                                  = 0
      max_bytes_to_sort                                  = 0
      max_bytes_to_transfer                              = 0
      max_columns_to_read                                = 0
      max_execution_time                                 = 0
      max_expanded_ast_elements                          = 0
      max_insert_block_size                              = 0
      max_memory_usage                                   = 0
      max_memory_usage_for_user                          = 0
      max_network_bandwidth                              = 0
      max_network_bandwidth_for_user                     = 0
      max_query_size                                     = 0
      max_replica_delay_for_distributed_queries          = 0
      max_result_bytes                                   = 0
      max_result_rows                                    = 0
      max_rows_in_distinct                               = 0
      max_rows_in_join                                   = 0
      max_rows_in_set                                    = 0
      max_rows_to_group_by                               = 0
      max_rows_to_read                                   = 0
      max_rows_to_sort                                   = 0
      max_rows_to_transfer                               = 0
      max_temporary_columns                              = 0
      max_temporary_non_const_columns                    = 0
      max_threads                                        = 0
      merge_tree_max_bytes_to_use_cache                  = 0
      merge_tree_max_rows_to_use_cache                   = 0
      merge_tree_min_bytes_for_concurrent_read           = 0
      merge_tree_min_rows_for_concurrent_read            = 0
      min_bytes_to_use_direct_io                         = 0
      min_count_to_compile                               = 0
      min_count_to_compile_expression                    = 0
      min_execution_speed                                = 0
      min_execution_speed_bytes                          = 0
      min_insert_block_size_bytes                        = 0
      min_insert_block_size_rows                         = 0
      output_format_json_quote_64bit_integers            = false
      output_format_json_quote_denormals                 = false
      priority                                           = 0
      quota_mode                                         = "unspecified"
      read_overflow_mode                                 = "unspecified"
      readonly                                           = 0
      receive_timeout                                    = 0
      replication_alter_partitions_sync                  = 0
      result_overflow_mode                               = "unspecified"
      select_sequential_consistency                      = false
	  deduplicate_blocks_in_dependent_materialized_views = false
      send_progress_in_http_headers                      = false
      send_timeout                                       = 0
      set_overflow_mode                                  = "unspecified"
      skip_unavailable_shards                            = false
      sort_overflow_mode                                 = "unspecified"
      timeout_overflow_mode                              = "unspecified"
      transfer_overflow_mode                             = "unspecified"
      transform_null_in                                  = false
      use_uncompressed_cache                             = false
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]
  service_account_id = "${yandex_iam_service_account.sa.id}"

  maintenance_window {
    %s
  }

  access {
	web_sql       = true
	data_lens     = true
	metrika       = true
	serverless    = true
	data_transfer = true
	yandex_query  = true
  }

  deletion_protection = %t
  backup_retain_period_days = 12

  timeouts {
	create = "1h"
	update = "1h"
	delete = "30m"
  }
}
`, name, desc, environment, chVersion, maintenanceWindow, deletionProtection)
}

func testAccMDBClickHouseClusterConfigUpdated(name, desc, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo" {
  name           = "%s"
  description    = "%s"
  environment    = "PRESTABLE"
  version        = "%s"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"

  labels = {
    new_key = "new_value"
  }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  database {
    name = "testdb"
  }

  database {
    name = "newdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
    settings {
      add_http_cors_header                               = true
      allow_ddl                                          = false
      compile                                            = false
      compile_expressions                                = false
      connect_timeout                                    = 44000
      count_distinct_implementation                      = "uniq_combined_64"
      distinct_overflow_mode                             = "unspecified"
      distributed_aggregation_memory_efficient           = false
      distributed_ddl_task_timeout                       = 0
      distributed_product_mode                           = "unspecified"
      empty_result_for_aggregation_by_empty_set          = false
      enable_http_compression                            = false
      fallback_to_stale_replicas_for_distributed_queries = false
      force_index_by_date                                = false
      force_primary_key                                  = false
      group_by_overflow_mode                             = "unspecified"
      group_by_two_level_threshold                       = 0
      group_by_two_level_threshold_bytes                 = 0
      http_connection_timeout                            = 0
      http_headers_progress_interval                     = 0
      http_receive_timeout                               = 0
      http_send_timeout                                  = 0
      input_format_defaults_for_omitted_fields           = false
	  input_format_null_as_default						 = false
	  input_format_with_names_use_header				 = false
      input_format_values_interpret_expressions          = false
      insert_quorum                                      = 0
      insert_quorum_timeout                              = 0
	  insert_quorum_parallel							 = false
      join_overflow_mode                                 = "unspecified"
	  join_algorithm									 = []
	  any_join_distinct_right_table_keys				 = false
      join_use_nulls                                     = false
      joined_subquery_requires_alias                     = false
      low_cardinality_allow_in_native_format             = false
      max_ast_depth                                      = 0
      max_ast_elements                                   = 0
      max_block_size                                     = 0
      max_bytes_before_external_group_by                 = 0
      max_bytes_before_external_sort                     = 0
      max_bytes_in_distinct                              = 0
      max_bytes_in_join                                  = 0
      max_bytes_in_set                                   = 0
      max_bytes_to_read                                  = 0
      max_bytes_to_sort                                  = 0
      max_bytes_to_transfer                              = 0
      max_columns_to_read                                = 0
      max_execution_time                                 = 0
      max_expanded_ast_elements                          = 0
      max_insert_block_size                              = 0
      max_memory_usage                                   = 0
      max_memory_usage_for_user                          = 0
      max_network_bandwidth                              = 0
      max_network_bandwidth_for_user                     = 0
      max_query_size                                     = 0
      max_replica_delay_for_distributed_queries          = 0
      max_result_bytes                                   = 0
      max_result_rows                                    = 0
      max_rows_in_distinct                               = 0
      max_rows_in_join                                   = 0
      max_rows_in_set                                    = 0
      max_rows_to_group_by                               = 0
      max_rows_to_read                                   = 0
      max_rows_to_sort                                   = 0
      max_rows_to_transfer                               = 0
      max_temporary_columns                              = 0
      max_temporary_non_const_columns                    = 0
      max_threads                                        = 0
      merge_tree_max_bytes_to_use_cache                  = 0
      merge_tree_max_rows_to_use_cache                   = 0
      merge_tree_min_bytes_for_concurrent_read           = 0
      merge_tree_min_rows_for_concurrent_read            = 0
      min_bytes_to_use_direct_io                         = 0
      min_count_to_compile                               = 0
      min_count_to_compile_expression                    = 0
      min_execution_speed                                = 0
      min_execution_speed_bytes                          = 0
      min_insert_block_size_bytes                        = 0
      min_insert_block_size_rows                         = 0
      output_format_json_quote_64bit_integers            = false
      output_format_json_quote_denormals                 = false
      priority                                           = 0
      quota_mode                                         = "unspecified"
      read_overflow_mode                                 = "unspecified"
      readonly                                           = 0
      receive_timeout                                    = 0
      replication_alter_partitions_sync                  = 0
      result_overflow_mode                               = "unspecified"
      select_sequential_consistency                      = false
	  deduplicate_blocks_in_dependent_materialized_views = false
      send_progress_in_http_headers                      = false
      send_timeout                                       = 0
      set_overflow_mode                                  = "unspecified"
      skip_unavailable_shards                            = false
      sort_overflow_mode                                 = "unspecified"
      timeout_overflow_mode                              = "unspecified"
      transfer_overflow_mode                             = "unspecified"
      transform_null_in                                  = false
      use_uncompressed_cache                             = false
    }
  }

  user {
    name     = "mary"
    password = "qwerty123"
    permission {
      database_name = "newdb"
    }
    permission {
      database_name = "testdb"
    }
    settings {
      add_http_cors_header                               = false
      allow_ddl                                          = false
      compile                                            = false
      compile_expressions                                = false
      connect_timeout                                    = 0
      count_distinct_implementation                      = "unspecified"
      distinct_overflow_mode                             = "unspecified"
      distributed_aggregation_memory_efficient           = false
      distributed_ddl_task_timeout                       = 0
      distributed_product_mode                           = "unspecified"
      empty_result_for_aggregation_by_empty_set          = false
      enable_http_compression                            = false
      fallback_to_stale_replicas_for_distributed_queries = false
      force_index_by_date                                = false
      force_primary_key                                  = false
      group_by_overflow_mode                             = "unspecified"
      group_by_two_level_threshold                       = 0
      group_by_two_level_threshold_bytes                 = 0
      http_connection_timeout                            = 0
      http_headers_progress_interval                     = 0
      http_receive_timeout                               = 0
      http_send_timeout                                  = 0
      input_format_defaults_for_omitted_fields           = false
	  input_format_null_as_default						 = false
	  input_format_with_names_use_header				 = false
      input_format_values_interpret_expressions          = false
      insert_quorum                                      = 0
      insert_quorum_timeout                              = 0
	  insert_quorum_parallel							 = false
      join_overflow_mode                                 = "unspecified"
	  join_algorithm									 = []
	  any_join_distinct_right_table_keys				 = false
      join_use_nulls                                     = false
      joined_subquery_requires_alias                     = false
      low_cardinality_allow_in_native_format             = false
      max_ast_depth                                      = 0
      max_ast_elements                                   = 0
      max_block_size                                     = 0
      max_bytes_before_external_group_by                 = 0
      max_bytes_before_external_sort                     = 0
      max_bytes_in_distinct                              = 0
      max_bytes_in_join                                  = 0
      max_bytes_in_set                                   = 0
      max_bytes_to_read                                  = 0
      max_bytes_to_sort                                  = 0
      max_bytes_to_transfer                              = 0
      max_columns_to_read                                = 0
      max_execution_time                                 = 0
      max_expanded_ast_elements                          = 0
      max_insert_block_size                              = 0
      max_memory_usage                                   = 0
      max_memory_usage_for_user                          = 0
      max_network_bandwidth                              = 0
      max_network_bandwidth_for_user                     = 0
      max_query_size                                     = 0
      max_replica_delay_for_distributed_queries          = 0
      max_result_bytes                                   = 0
      max_result_rows                                    = 0
      max_rows_in_distinct                               = 0
      max_rows_in_join                                   = 0
      max_rows_in_set                                    = 0
      max_rows_to_group_by                               = 0
      max_rows_to_read                                   = 0
      max_rows_to_sort                                   = 0
      max_rows_to_transfer                               = 0
      max_temporary_columns                              = 0
      max_temporary_non_const_columns                    = 0
      max_threads                                        = 0
      merge_tree_max_bytes_to_use_cache                  = 0
      merge_tree_max_rows_to_use_cache                   = 0
      merge_tree_min_bytes_for_concurrent_read           = 0
      merge_tree_min_rows_for_concurrent_read            = 0
      min_bytes_to_use_direct_io                         = 0
      min_count_to_compile                               = 0
      min_count_to_compile_expression                    = 0
      min_execution_speed                                = 0
      min_execution_speed_bytes                          = 0
      min_insert_block_size_bytes                        = 0
      min_insert_block_size_rows                         = 0
      output_format_json_quote_64bit_integers            = false
      output_format_json_quote_denormals                 = false
      priority                                           = 0
      quota_mode                                         = "unspecified"
      read_overflow_mode                                 = "unspecified"
      readonly                                           = 0
      receive_timeout                                    = 0
      replication_alter_partitions_sync                  = 0
      result_overflow_mode                               = "unspecified"
      select_sequential_consistency                      = false
	  deduplicate_blocks_in_dependent_materialized_views = false
      send_progress_in_http_headers                      = false
      send_timeout                                       = 0
      set_overflow_mode                                  = "unspecified"
      skip_unavailable_shards                            = false
      sort_overflow_mode                                 = "unspecified"
      timeout_overflow_mode                              = "unspecified"
      transfer_overflow_mode                             = "unspecified"
      transform_null_in                                  = false
      use_uncompressed_cache                             = false
    }
    quota {
      interval_duration = 3600000
      queries           = 1000
    }
    quota {
      interval_duration = 79800000
      queries           = 5000
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}", "${yandex_vpc_security_group.mdb-ch-test-sg-y.id}"]

  format_schema {
    name = "test_schema"
    type = "FORMAT_SCHEMA_TYPE_CAPNPROTO"
    uri  = "%s/${yandex_storage_bucket.tmp_bucket.bucket}/test.capnp"
  }

  maintenance_window {
    type = "ANYTIME"
  }

  cloud_storage {
    enabled = true
  }

  deletion_protection = false
  backup_retain_period_days = 13
}
`, name, desc, chVersion, StorageEndpointUrl)
}

func testAccMDBClickHouseClusterConfigUser(name, desc, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo" {
  name                     = "%s"
  description              = "%s"
  environment              = "PRESTABLE"
  version                  = "%s"
  network_id               = "${yandex_vpc_network.mdb-ch-test-net.id}"
  copy_schema_on_new_hosts = true

  labels = {
    new_key = "new_value"
  }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  database {
    name = "testdb"
  }

  database {
    name = "newdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
    settings {
      add_http_cors_header                               = true
      allow_ddl                                          = false
      compile                                            = false
      compile_expressions                                = false
      connect_timeout                                    = 44000
      count_distinct_implementation                      = "uniq_hll_12"
      distinct_overflow_mode                             = "unspecified"
      distributed_aggregation_memory_efficient           = false
      distributed_ddl_task_timeout                       = 0
      distributed_product_mode                           = "unspecified"
      empty_result_for_aggregation_by_empty_set          = false
      enable_http_compression                            = false
      fallback_to_stale_replicas_for_distributed_queries = false
      force_index_by_date                                = false
      force_primary_key                                  = false
      group_by_overflow_mode                             = "unspecified"
      group_by_two_level_threshold                       = 0
      group_by_two_level_threshold_bytes                 = 0
      http_connection_timeout                            = 0
      http_headers_progress_interval                     = 0
      http_receive_timeout                               = 0
      http_send_timeout                                  = 0
      input_format_defaults_for_omitted_fields           = false
	  input_format_null_as_default						 = false
	  input_format_with_names_use_header				 = false
      input_format_values_interpret_expressions          = false
      insert_quorum                                      = 0
      insert_quorum_timeout                              = 0
	  insert_quorum_parallel							 = false
      join_overflow_mode                                 = "unspecified"
	  join_algorithm									 = []
	  any_join_distinct_right_table_keys				 = false
      join_use_nulls                                     = false
      joined_subquery_requires_alias                     = false
      low_cardinality_allow_in_native_format             = false
      max_ast_depth                                      = 0
      max_ast_elements                                   = 0
      max_block_size                                     = 0
      max_bytes_before_external_group_by                 = 0
      max_bytes_before_external_sort                     = 0
      max_bytes_in_distinct                              = 0
      max_bytes_in_join                                  = 0
      max_bytes_in_set                                   = 0
      max_bytes_to_read                                  = 0
      max_bytes_to_sort                                  = 0
      max_bytes_to_transfer                              = 0
      max_columns_to_read                                = 0
      max_execution_time                                 = 0
      max_expanded_ast_elements                          = 0
      max_insert_block_size                              = 0
      max_memory_usage                                   = 0
      max_memory_usage_for_user                          = 0
      max_network_bandwidth                              = 0
      max_network_bandwidth_for_user                     = 0
      max_query_size                                     = 0
      max_replica_delay_for_distributed_queries          = 0
      max_result_bytes                                   = 0
      max_result_rows                                    = 0
      max_rows_in_distinct                               = 0
      max_rows_in_join                                   = 0
      max_rows_in_set                                    = 0
      max_rows_to_group_by                               = 0
      max_rows_to_read                                   = 0
      max_rows_to_sort                                   = 0
      max_rows_to_transfer                               = 0
      max_temporary_columns                              = 0
      max_temporary_non_const_columns                    = 0
      max_threads                                        = 0
      merge_tree_max_bytes_to_use_cache                  = 0
      merge_tree_max_rows_to_use_cache                   = 0
      merge_tree_min_bytes_for_concurrent_read           = 0
      merge_tree_min_rows_for_concurrent_read            = 0
      min_bytes_to_use_direct_io                         = 0
      min_count_to_compile                               = 0
      min_count_to_compile_expression                    = 0
      min_execution_speed                                = 0
      min_execution_speed_bytes                          = 0
      min_insert_block_size_bytes                        = 0
      min_insert_block_size_rows                         = 0
      output_format_json_quote_64bit_integers            = false
      output_format_json_quote_denormals                 = false
      priority                                           = 0
      quota_mode                                         = "unspecified"
      read_overflow_mode                                 = "unspecified"
      readonly                                           = 0
      receive_timeout                                    = 0
      replication_alter_partitions_sync                  = 0
      result_overflow_mode                               = "unspecified"
      select_sequential_consistency                      = false
	  deduplicate_blocks_in_dependent_materialized_views = false
      send_progress_in_http_headers                      = false
      send_timeout                                       = 0
      set_overflow_mode                                  = "unspecified"
      skip_unavailable_shards                            = false
      sort_overflow_mode                                 = "unspecified"
      timeout_overflow_mode                              = "unspecified"
      transfer_overflow_mode                             = "unspecified"
      transform_null_in                                  = false
      use_uncompressed_cache                             = false
    }
  }

  user {
    name     = "mary"
    password = "qwerty123"
    permission {
      database_name = "newdb"
    }
    permission {
      database_name = "testdb"
    }
    settings {
      add_http_cors_header                               = false
      allow_ddl                                          = false
      compile                                            = false
      compile_expressions                                = false
      connect_timeout                                    = 0
      count_distinct_implementation                      = "unspecified"
      distinct_overflow_mode                             = "unspecified"
      distributed_aggregation_memory_efficient           = false
      distributed_ddl_task_timeout                       = 0
      distributed_product_mode                           = "unspecified"
      empty_result_for_aggregation_by_empty_set          = false
      enable_http_compression                            = false
      fallback_to_stale_replicas_for_distributed_queries = false
      force_index_by_date                                = false
      force_primary_key                                  = false
      group_by_overflow_mode                             = "unspecified"
      group_by_two_level_threshold                       = 0
      group_by_two_level_threshold_bytes                 = 0
      http_connection_timeout                            = 0
      http_headers_progress_interval                     = 0
      http_receive_timeout                               = 0
      http_send_timeout                                  = 0
      input_format_defaults_for_omitted_fields           = false
	  input_format_null_as_default						 = false
	  input_format_with_names_use_header				 = false
      input_format_values_interpret_expressions          = false
      insert_quorum                                      = 0
      insert_quorum_timeout                              = 0
	  insert_quorum_parallel							 = false
      join_overflow_mode                                 = "unspecified"
	  join_algorithm									 = []
	  any_join_distinct_right_table_keys				 = false
      join_use_nulls                                     = false
      joined_subquery_requires_alias                     = false
      low_cardinality_allow_in_native_format             = false
      max_ast_depth                                      = 0
      max_ast_elements                                   = 0
      max_block_size                                     = 0
      max_bytes_before_external_group_by                 = 0
      max_bytes_before_external_sort                     = 0
      max_bytes_in_distinct                              = 0
      max_bytes_in_join                                  = 0
      max_bytes_in_set                                   = 0
      max_bytes_to_read                                  = 0
      max_bytes_to_sort                                  = 0
      max_bytes_to_transfer                              = 0
      max_columns_to_read                                = 0
      max_execution_time                                 = 0
      max_expanded_ast_elements                          = 0
      max_insert_block_size                              = 0
      max_memory_usage                                   = 0
      max_memory_usage_for_user                          = 0
      max_network_bandwidth                              = 0
      max_network_bandwidth_for_user                     = 0
      max_query_size                                     = 0
      max_replica_delay_for_distributed_queries          = 0
      max_result_bytes                                   = 0
      max_result_rows                                    = 0
      max_rows_in_distinct                               = 0
      max_rows_in_join                                   = 0
      max_rows_in_set                                    = 0
      max_rows_to_group_by                               = 0
      max_rows_to_read                                   = 0
      max_rows_to_sort                                   = 0
      max_rows_to_transfer                               = 0
      max_temporary_columns                              = 0
      max_temporary_non_const_columns                    = 0
      max_threads                                        = 0
      merge_tree_max_bytes_to_use_cache                  = 0
      merge_tree_max_rows_to_use_cache                   = 0
      merge_tree_min_bytes_for_concurrent_read           = 0
      merge_tree_min_rows_for_concurrent_read            = 0
      min_bytes_to_use_direct_io                         = 0
      min_count_to_compile                               = 0
      min_count_to_compile_expression                    = 0
      min_execution_speed                                = 0
      min_execution_speed_bytes                          = 0
      min_insert_block_size_bytes                        = 0
      min_insert_block_size_rows                         = 0
      output_format_json_quote_64bit_integers            = false
      output_format_json_quote_denormals                 = false
      priority                                           = 0
      quota_mode                                         = "unspecified"
      read_overflow_mode                                 = "unspecified"
      readonly                                           = 0
      receive_timeout                                    = 0
      replication_alter_partitions_sync                  = 0
      result_overflow_mode                               = "unspecified"
      select_sequential_consistency                      = false
	  deduplicate_blocks_in_dependent_materialized_views = false
      send_progress_in_http_headers                      = false
      send_timeout                                       = 0
      set_overflow_mode                                  = "unspecified"
      skip_unavailable_shards                            = false
      sort_overflow_mode                                 = "unspecified"
      timeout_overflow_mode                              = "unspecified"
      transfer_overflow_mode                             = "unspecified"
      transform_null_in                                  = false
      use_uncompressed_cache                             = false
    }
    quota {
      interval_duration = 3600000
      queries           = 2000
    }
    quota {
      interval_duration = 7200000
      queries           = 3000
    }
    quota {
      interval_duration = 79800000
      queries           = 5000
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]

  format_schema {
    name = "test_schema"
    type = "FORMAT_SCHEMA_TYPE_CAPNPROTO"
    uri  = "%s/${yandex_storage_bucket.tmp_bucket.bucket}/test2.capnp"
  }

  format_schema {
    name = "test_schema2"
    type = "FORMAT_SCHEMA_TYPE_PROTOBUF"
    uri  = "%s/${yandex_storage_bucket.tmp_bucket.bucket}/test.proto"
  }

  cloud_storage {
    enabled = true
  }
}
`, name, desc, chVersion, StorageEndpointUrl, StorageEndpointUrl)
}

func testAccMDBClickHouseClusterResourceCoordinators(name, desc, bucket string, randInt int, version string, resourcesCluster, resourcesZookeeper *clickhouse.Resources, coordinatorType string) string {
	coordinatorHosts := ""
	if coordinatorType != "" {
		coordinatorHosts = fmt.Sprintf(`
  host {
    type      = "%[1]s"
    zone      = "ru-central1-a"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-a.id}"
  }

  host {
    type      = "%[1]s"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  host {
    type      = "%[1]s"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }
`, coordinatorType)
	}

	return fmt.Sprintf(clickHouseMultiZoneVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo" {
  name                     = "%s"
  description              = "%s"
  environment              = "PRESTABLE"
  version                  = "%s"
  network_id               = "${yandex_vpc_network.mdb-ch-test-net.id}"
  copy_schema_on_new_hosts = true

  clickhouse {
    # resources
	%s
  }

  zookeeper {
    # resources
	%s
  }

  database {
    name = "testdb"
  }

  database {
    name = "newdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-a"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-a.id}"
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }
%s
  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]
}
`, name, desc, version,
		buildResources(resourcesCluster),
		buildResources(resourcesZookeeper),
		coordinatorHosts)
}

func testAccMDBClickHouseClusterConfigSharded(name string, clusterDiskSize int, firstShardDiskSize, secondShardDiskSize int, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseMultiZoneVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "bar" {
  name           = "%s"
  description    = "ClickHouse Sharded Cluster Terraform Test"
  environment    = "PRESTABLE"
  network_id     = yandex_vpc_network.mdb-ch-test-net.id
  admin_password = "strong_password"

  clickhouse {
    resources {
      resource_preset_id = "s3-c2-m8"
      disk_type_id       = "network-ssd"
      disk_size          = %d
    }
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
  }

  shard {
	name = "shard1"
	weight = 11
	resources {
      resource_preset_id = "s3-c2-m8"
      disk_type_id       = "network-ssd"
      disk_size          = %d
    }
  }

  shard {
	name = "shard2"
	weight = 22
	resources {
      resource_preset_id = "s3-c4-m16"
      disk_type_id       = "network-ssd"
      disk_size          = %d
    }
  }

  host {
    type             = "CLICKHOUSE"
    zone             = "ru-central1-a"
    subnet_id        = yandex_vpc_subnet.mdb-ch-test-subnet-a.id
    shard_name       = "shard1"
    assign_public_ip = false
  }

  host {
    type             = "CLICKHOUSE"
    zone             = "ru-central1-d"
    subnet_id        = yandex_vpc_subnet.mdb-ch-test-subnet-d.id
    shard_name       = "shard2"
    assign_public_ip = false
  }

  shard_group {
    name        = "test_group"
    description = "test shard group"
    shard_names = [
      "shard1",
      "shard2",
    ]
  }

  shard_group {
    name        = "test_group_2"
    description = "shard group to delete"
    shard_names = [
      "shard1",
    ]
  }

  timeouts {
	create = "1h"
	update = "1h"
	delete = "30m"
  }
}
`, name, clusterDiskSize, firstShardDiskSize, secondShardDiskSize)
}

func testAccMDBClickHouseClusterConfigShardedUpdated(name string, clusterDiskSize int, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseMultiZoneVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "bar" {
  name           = "%s"
  description    = "ClickHouse Sharded Cluster Terraform Test"
  environment    = "PRESTABLE"
  network_id     = yandex_vpc_network.mdb-ch-test-net.id
  admin_password = "strong_password"

  clickhouse {
    resources {
      resource_preset_id = "s3-c2-m8"
      disk_type_id       = "network-ssd"
      disk_size          = %d
    }
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
  }

  host {
    type             = "CLICKHOUSE"
    zone             = "ru-central1-a"
    subnet_id        = yandex_vpc_subnet.mdb-ch-test-subnet-a.id
    shard_name       = "shard1"
    assign_public_ip = true
  }

  host {
    type             = "CLICKHOUSE"
    zone             = "ru-central1-d"
    subnet_id        = yandex_vpc_subnet.mdb-ch-test-subnet-d.id
    shard_name       = "shard3"
    assign_public_ip = true
  }

  shard {
	name = "shard1"
	weight = 110
  }

  shard {
	name = "shard3"
	weight = 330
  }

  shard_group {
    name        = "test_group"
    description = "updated shard group"
    shard_names = [
      "shard1",
      "shard3",
    ]
  }

  shard_group {
    name        = "test_group_3"
    description = "new shard group"
    shard_names = [
      "shard1",
    ]
  }

  timeouts {
	create = "1h"
	update = "1h"
	delete = "30m"
  }

}
`, name, clusterDiskSize)
}

func testAccMDBClickHouseClusterConfigSqlManaged(name, desc, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo" {
  depends_on = [
    yandex_storage_object.test_ml_model
  ]

  name                    = "%s"
  description             = "%s"
  environment             = "PRESTABLE"
  network_id              = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password          = "strong_password"
  sql_user_management     = true
  sql_database_management = true

  labels = {
    test_key = "test_value"
   }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]
}
`, name, desc)
}

func testAccMDBClickHouseClusterConfigDefaultCloudStorage(name, desc, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "cloud" {
  depends_on = [
    yandex_storage_object.test_ml_model
  ]

  name                    = "%s"
  description             = "%s"
  environment             = "PRESTABLE"
  network_id              = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password          = "strong_password"
  version                 = "%s"

  labels = {
    test_key = "test_value"
   }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }
  
  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
    settings {
      add_http_cors_header                               = true
      allow_ddl                                          = false
      compile                                            = false
      compile_expressions                                = false
      connect_timeout                                    = 44000
      count_distinct_implementation                      = "uniq_hll_12"
      distinct_overflow_mode                             = "unspecified"
      distributed_aggregation_memory_efficient           = false
      distributed_ddl_task_timeout                       = 0
      distributed_product_mode                           = "unspecified"
      empty_result_for_aggregation_by_empty_set          = false
      enable_http_compression                            = false
      fallback_to_stale_replicas_for_distributed_queries = false
      force_index_by_date                                = false
      force_primary_key                                  = false
      group_by_overflow_mode                             = "unspecified"
      group_by_two_level_threshold                       = 0
      group_by_two_level_threshold_bytes                 = 0
      http_connection_timeout                            = 0
      http_headers_progress_interval                     = 0
      http_receive_timeout                               = 0
      http_send_timeout                                  = 0
      input_format_defaults_for_omitted_fields           = false
	  input_format_null_as_default						 = false
	  input_format_with_names_use_header				 = false
      input_format_values_interpret_expressions          = false
      insert_quorum                                      = 0
      insert_quorum_timeout                              = 0
	  insert_quorum_parallel							 = false
      join_overflow_mode                                 = "unspecified"
	  join_algorithm									 = []
	  any_join_distinct_right_table_keys				 = false
      join_use_nulls                                     = false
      joined_subquery_requires_alias                     = false
      low_cardinality_allow_in_native_format             = false
      max_ast_depth                                      = 0
      max_ast_elements                                   = 0
      max_block_size                                     = 0
      max_bytes_before_external_group_by                 = 0
      max_bytes_before_external_sort                     = 0
      max_bytes_in_distinct                              = 0
      max_bytes_in_join                                  = 0
      max_bytes_in_set                                   = 0
      max_bytes_to_read                                  = 0
      max_bytes_to_sort                                  = 0
      max_bytes_to_transfer                              = 0
      max_columns_to_read                                = 0
      max_execution_time                                 = 0
      max_expanded_ast_elements                          = 0
      max_insert_block_size                              = 0
      max_memory_usage                                   = 0
      max_memory_usage_for_user                          = 0
      max_network_bandwidth                              = 0
      max_network_bandwidth_for_user                     = 0
      max_query_size                                     = 0
      max_replica_delay_for_distributed_queries          = 0
      max_result_bytes                                   = 0
      max_result_rows                                    = 0
      max_rows_in_distinct                               = 0
      max_rows_in_join                                   = 0
      max_rows_in_set                                    = 0
      max_rows_to_group_by                               = 0
      max_rows_to_read                                   = 0
      max_rows_to_sort                                   = 0
      max_rows_to_transfer                               = 0
      max_temporary_columns                              = 0
      max_temporary_non_const_columns                    = 0
      max_threads                                        = 0
      merge_tree_max_bytes_to_use_cache                  = 0
      merge_tree_max_rows_to_use_cache                   = 0
      merge_tree_min_bytes_for_concurrent_read           = 0
      merge_tree_min_rows_for_concurrent_read            = 0
      min_bytes_to_use_direct_io                         = 0
      min_count_to_compile                               = 0
      min_count_to_compile_expression                    = 0
      min_execution_speed                                = 0
      min_execution_speed_bytes                          = 0
      min_insert_block_size_bytes                        = 0
      min_insert_block_size_rows                         = 0
      output_format_json_quote_64bit_integers            = false
      output_format_json_quote_denormals                 = false
      priority                                           = 0
      quota_mode                                         = "unspecified"
      read_overflow_mode                                 = "unspecified"
      readonly                                           = 0
      receive_timeout                                    = 0
      replication_alter_partitions_sync                  = 0
      result_overflow_mode                               = "unspecified"
      select_sequential_consistency                      = false
	  deduplicate_blocks_in_dependent_materialized_views = false
      send_progress_in_http_headers                      = false
      send_timeout                                       = 0
      set_overflow_mode                                  = "unspecified"
      skip_unavailable_shards                            = false
      sort_overflow_mode                                 = "unspecified"
      timeout_overflow_mode                              = "unspecified"
      transfer_overflow_mode                             = "unspecified"
      transform_null_in                                  = false
      use_uncompressed_cache                             = false
    }
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]

  timeouts {
	create = "1h"
	update = "1h"
	delete = "30m"
  }
}
`, name, desc, chVersion)
}

func testAccMDBClickHouseClusterConfigCloudStorage(name, desc, bucket string, randInt int, enabled bool, moveFactor float64, dataCacheEnabled bool, dataCacheMaxSize int64, preferNotToMerge bool) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "cloud" {
  depends_on = [
    yandex_storage_object.test_ml_model
  ]

  name                    = "%s"
  description             = "%s"
  environment             = "PRESTABLE"
  network_id              = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password          = "strong_password"
  version                 = "%s"

  labels = {
    test_key = "test_value"
   }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }
  
  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
    password = "password"
    permission {
      database_name = "testdb"
    }
    settings {
      add_http_cors_header                               = true
      allow_ddl                                          = false
      compile                                            = false
      compile_expressions                                = false
      connect_timeout                                    = 44000
      count_distinct_implementation                      = "uniq_hll_12"
      distinct_overflow_mode                             = "unspecified"
      distributed_aggregation_memory_efficient           = false
      distributed_ddl_task_timeout                       = 0
      distributed_product_mode                           = "unspecified"
      empty_result_for_aggregation_by_empty_set          = false
      enable_http_compression                            = false
      fallback_to_stale_replicas_for_distributed_queries = false
      force_index_by_date                                = false
      force_primary_key                                  = false
      group_by_overflow_mode                             = "unspecified"
      group_by_two_level_threshold                       = 0
      group_by_two_level_threshold_bytes                 = 0
      http_connection_timeout                            = 0
      http_headers_progress_interval                     = 0
      http_receive_timeout                               = 0
      http_send_timeout                                  = 0
      input_format_defaults_for_omitted_fields           = false
	  input_format_null_as_default						 = false
	  input_format_with_names_use_header				 = false
      input_format_values_interpret_expressions          = false
      insert_quorum                                      = 0
      insert_quorum_timeout                              = 0
	  insert_quorum_parallel							 = false
      join_overflow_mode                                 = "unspecified"
	  join_algorithm									 = []
	  any_join_distinct_right_table_keys				 = false
      join_use_nulls                                     = false
      joined_subquery_requires_alias                     = false
      low_cardinality_allow_in_native_format             = false
      max_ast_depth                                      = 0
      max_ast_elements                                   = 0
      max_block_size                                     = 0
      max_bytes_before_external_group_by                 = 0
      max_bytes_before_external_sort                     = 0
      max_bytes_in_distinct                              = 0
      max_bytes_in_join                                  = 0
      max_bytes_in_set                                   = 0
      max_bytes_to_read                                  = 0
      max_bytes_to_sort                                  = 0
      max_bytes_to_transfer                              = 0
      max_columns_to_read                                = 0
      max_execution_time                                 = 0
      max_expanded_ast_elements                          = 0
      max_insert_block_size                              = 0
      max_memory_usage                                   = 0
      max_memory_usage_for_user                          = 0
      max_network_bandwidth                              = 0
      max_network_bandwidth_for_user                     = 0
      max_query_size                                     = 0
      max_replica_delay_for_distributed_queries          = 0
      max_result_bytes                                   = 0
      max_result_rows                                    = 0
      max_rows_in_distinct                               = 0
      max_rows_in_join                                   = 0
      max_rows_in_set                                    = 0
      max_rows_to_group_by                               = 0
      max_rows_to_read                                   = 0
      max_rows_to_sort                                   = 0
      max_rows_to_transfer                               = 0
      max_temporary_columns                              = 0
      max_temporary_non_const_columns                    = 0
      max_threads                                        = 0
      merge_tree_max_bytes_to_use_cache                  = 0
      merge_tree_max_rows_to_use_cache                   = 0
      merge_tree_min_bytes_for_concurrent_read           = 0
      merge_tree_min_rows_for_concurrent_read            = 0
      min_bytes_to_use_direct_io                         = 0
      min_count_to_compile                               = 0
      min_count_to_compile_expression                    = 0
      min_execution_speed                                = 0
      min_execution_speed_bytes                          = 0
      min_insert_block_size_bytes                        = 0
      min_insert_block_size_rows                         = 0
      output_format_json_quote_64bit_integers            = false
      output_format_json_quote_denormals                 = false
      priority                                           = 0
      quota_mode                                         = "unspecified"
      read_overflow_mode                                 = "unspecified"
      readonly                                           = 0
      receive_timeout                                    = 0
      replication_alter_partitions_sync                  = 0
      result_overflow_mode                               = "unspecified"
      select_sequential_consistency                      = false
	  deduplicate_blocks_in_dependent_materialized_views = false
      send_progress_in_http_headers                      = false
      send_timeout                                       = 0
      set_overflow_mode                                  = "unspecified"
      skip_unavailable_shards                            = false
      sort_overflow_mode                                 = "unspecified"
      timeout_overflow_mode                              = "unspecified"
      transfer_overflow_mode                             = "unspecified"
      transform_null_in                                  = false
      use_uncompressed_cache                             = false
    }
  }

  cloud_storage {
    enabled = %t
	move_factor = %f
	data_cache_enabled = %t
	data_cache_max_size = %d
	prefer_not_to_merge = %t
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]
}
`, name, desc, chVersion, enabled, moveFactor, dataCacheEnabled, dataCacheMaxSize, preferNotToMerge)
}

func testAccMDBClickHouseClusterConfigEmbeddedKeeper(name, desc, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "keeper" {
  depends_on = [
    yandex_storage_object.test_ml_model
  ]

  name        = "%s"
  description = "%s"
  environment = "PRESTABLE"
  network_id  = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"
  sql_user_management     = true
  sql_database_management = true
  embedded_keeper = true

  labels = {
    test_key = "test_value"
  }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]
}
`, name, desc)
}

func testAccMDBClickHouseClusterResources(name, desc, bucket string, randInt int, version string, resources *clickhouse.Resources) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo"{
  name           = "%s"
  description    = "%s"
  environment    = "PRESTABLE"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"
  version        = "%s"

  labels = {
    test_key = "test_value"
  }

  clickhouse {
	config {
		merge_tree {
			replicated_deduplication_window 						  = 100
			replicated_deduplication_window_seconds 				  = 1000
			parts_to_delay_insert 									  = 1000
			parts_to_throw_insert 									  = 3000
			max_replicated_merges_in_queue 							  = 1000
			number_of_free_entries_in_pool_to_lower_max_size_of_merge = 8
			max_bytes_to_merge_at_min_space_in_pool 			      = 1000000
			max_bytes_to_merge_at_max_space_in_pool					  = 16106127300
			min_bytes_for_wide_part 								  = 10485760
			min_rows_for_wide_part 								      = 14400
			ttl_only_drop_parts 									  = false
			allow_remote_fs_zero_copy_replication					  = false
			merge_with_ttl_timeout 									  = 14400
			merge_with_recompression_ttl_timeout 					  = 14400
			max_parts_in_total 										  = 100000
			max_number_of_merges_with_ttl_in_pool 					  = 2
			cleanup_delay_period 									  = 30
			number_of_free_entries_in_pool_to_execute_mutation		  = 30
		}
	}
    # resources 
	%s
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }
  
  timeouts {
	create = "1h"
	update = "1h"
	delete = "30m"
  }

}
`, name, desc, version, buildResources(resources))
}

func testAccMDBClickHouseClusterConfig(name, bucket, desc string, randInt int, version string, config *cfg.ClickhouseConfig) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo"{
  name           = "%s"
  description    = "%s"
  environment    = "PRESTABLE"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"
  version        = "%s"

  labels = {
    test_key = "test_value"
  }

  database {
	name = "default_db"
  }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }

	# config
	%s
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }
}
`, name, desc, version, buildClickhouseConfig(config))
}

func testAccMDBClickHouseClusterDiskEncrypted(name, bucket, desc string, randInt int, version string) string {
	return fmt.Sprintf(clickHouseVPCDependencies+kmsfixtures.DiskEncryptionKeyResource+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo"{
  name           = "%s"
  description    = "%s"
  environment    = "PRESTABLE"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"
  version        = "%s"

  labels = {
    test_key = "test_value"
  }

  database {
	name = "default_db"
  }

  clickhouse {
	config {
		merge_tree {
			replicated_deduplication_window 						  = 100
			replicated_deduplication_window_seconds 				  = 1000
			parts_to_delay_insert 									  = 1000
			parts_to_throw_insert 									  = 3000
			max_replicated_merges_in_queue 							  = 1000
			number_of_free_entries_in_pool_to_lower_max_size_of_merge = 8
			max_bytes_to_merge_at_min_space_in_pool 			      = 1000000
			max_bytes_to_merge_at_max_space_in_pool					  = 16106127300
			min_bytes_for_wide_part 								  = 10485760
			min_rows_for_wide_part 								      = 14400
			ttl_only_drop_parts 									  = false
			allow_remote_fs_zero_copy_replication					  = false
			merge_with_ttl_timeout 									  = 14400
			merge_with_recompression_ttl_timeout 					  = 14400
			max_parts_in_total 										  = 100000
			max_number_of_merges_with_ttl_in_pool 					  = 2
			cleanup_delay_period 									  = 30
			number_of_free_entries_in_pool_to_execute_mutation		  = 30
		}
	}

    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  disk_encryption_key_id = "${yandex_kms_symmetric_key.disk_encrypt.id}"
}
`, name, desc, version)
}

func buildResources(resources *clickhouse.Resources) string {
	return fmt.Sprintf(`
resources {
      resource_preset_id = "%s"
      disk_type_id       = "%s"
      disk_size          = %d
    }
`,
		resources.ResourcePresetId,
		resources.DiskTypeId,
		sdkcommon.ToGigabytes(resources.DiskSize))
}

func buildClickhouseConfig(config *cfg.ClickhouseConfig) string {
	return fmt.Sprintf(`
config {
      	log_level		                = "%s"
		max_connections                 = %d
		max_concurrent_queries          = %d
		keep_alive_timeout              = %d
		uncompressed_cache_size         = %d
		mark_cache_size                 = %d
		max_table_size_to_drop          = %d
		max_partition_size_to_drop      = %d
		timezone                        = "%s"
		query_log_retention_size        = %d
		query_log_retention_time        = %d
		query_thread_log_enabled        = %t
		query_thread_log_retention_size = %d
		query_thread_log_retention_time = %d
		part_log_retention_size         = %d
		part_log_retention_time         = %d
		metric_log_enabled              = %t
		metric_log_retention_size       = %d
		metric_log_retention_time       = %d
		trace_log_enabled               = %t
		trace_log_retention_size        = %d
		trace_log_retention_time        = %d
		text_log_enabled                = %t
		text_log_retention_size         = %d
		text_log_retention_time         = %d
		opentelemetry_span_log_enabled  = %t
		opentelemetry_span_log_retention_size  = %d
		opentelemetry_span_log_retention_time  = %d
		query_views_log_enabled  	    = %t
		query_views_log_retention_size = %d
		query_views_log_retention_time  = %d
		asynchronous_metric_log_enabled = %t
		asynchronous_metric_log_retention_size  = %d
		asynchronous_metric_log_retention_time  = %d
		session_log_enabled  			= %t
		session_log_retention_size  	= %d
		session_log_retention_time  	= %d
		zookeeper_log_enabled  			= %t
		zookeeper_log_retention_size   = %d
		zookeeper_log_retention_time    = %d
		asynchronous_insert_log_enabled = %t
		asynchronous_insert_log_retention_size  = %d
		asynchronous_insert_log_retention_time  = %d
		text_log_level                  = "%s"
		background_pool_size            = %d
		background_schedule_pool_size   = %d
		background_fetches_pool_size 	= %d
		background_move_pool_size		= %d
		background_distributed_schedule_pool_size  = %d
		background_buffer_flush_schedule_pool_size = %d
		background_common_pool_size     = %d
        background_message_broker_schedule_pool_size = %d
        background_merges_mutations_concurrency_ratio = %d
		default_database 				= "%s"
		total_memory_profiler_step 		= %d
		dictionaries_lazy_load = %t

		# merge_tree
		%s

		# kafka
		%s

		# kafka_topics
		%s

		# rabbitmq
		%s

		# compression
		%s

		# graphite_rollup
		%s

		# query_masking_rules
		%s

		# query_cache
		%s

		# jdbc_bridge
		%s
    }
`,
		config.LogLevel.String(),
		config.MaxConnections.GetValue(),
		config.MaxConcurrentQueries.GetValue(),
		config.KeepAliveTimeout.GetValue(),
		config.UncompressedCacheSize.GetValue(),
		config.MarkCacheSize.GetValue(),
		config.MaxTableSizeToDrop.GetValue(),
		config.MaxPartitionSizeToDrop.GetValue(),
		config.Timezone,
		config.QueryLogRetentionSize.GetValue(),
		config.QueryLogRetentionTime.GetValue(),
		config.QueryThreadLogEnabled.GetValue(),
		config.QueryThreadLogRetentionSize.GetValue(),
		config.QueryThreadLogRetentionTime.GetValue(),
		config.PartLogRetentionSize.GetValue(),
		config.PartLogRetentionTime.GetValue(),
		config.MetricLogEnabled.GetValue(),
		config.MetricLogRetentionSize.GetValue(),
		config.MetricLogRetentionTime.GetValue(),
		config.TraceLogEnabled.GetValue(),
		config.TraceLogRetentionSize.GetValue(),
		config.TraceLogRetentionTime.GetValue(),
		config.TextLogEnabled.GetValue(),
		config.TextLogRetentionSize.GetValue(),
		config.TextLogRetentionTime.GetValue(),
		config.OpentelemetrySpanLogEnabled.GetValue(),
		config.OpentelemetrySpanLogRetentionSize.GetValue(),
		config.OpentelemetrySpanLogRetentionTime.GetValue(),
		config.QueryViewsLogEnabled.GetValue(),
		config.QueryViewsLogRetentionSize.GetValue(),
		config.QueryViewsLogRetentionTime.GetValue(),
		config.AsynchronousMetricLogEnabled.GetValue(),
		config.AsynchronousMetricLogRetentionSize.GetValue(),
		config.AsynchronousMetricLogRetentionTime.GetValue(),
		config.SessionLogEnabled.GetValue(),
		config.SessionLogRetentionSize.GetValue(),
		config.SessionLogRetentionTime.GetValue(),
		config.ZookeeperLogEnabled.GetValue(),
		config.ZookeeperLogRetentionSize.GetValue(),
		config.ZookeeperLogRetentionTime.GetValue(),
		config.AsynchronousInsertLogEnabled.GetValue(),
		config.AsynchronousInsertLogRetentionSize.GetValue(),
		config.AsynchronousInsertLogRetentionTime.GetValue(),
		config.TextLogLevel.String(),
		config.BackgroundPoolSize.GetValue(),
		config.BackgroundSchedulePoolSize.GetValue(),
		config.BackgroundFetchesPoolSize.GetValue(),
		config.BackgroundMovePoolSize.GetValue(),
		config.BackgroundDistributedSchedulePoolSize.GetValue(),
		config.BackgroundBufferFlushSchedulePoolSize.GetValue(),
		config.BackgroundCommonPoolSize.GetValue(),
		config.BackgroundMessageBrokerSchedulePoolSize.GetValue(),
		config.BackgroundMergesMutationsConcurrencyRatio.GetValue(),
		config.DefaultDatabase.GetValue(),
		config.TotalMemoryProfilerStep.GetValue(),
		config.DictionariesLazyLoad.GetValue(),
		buildConfigForMergeTree(config.MergeTree),
		buildConfigForKafka(config.Kafka),
		buildConfigForKafkaTopics(config.KafkaTopics),
		buildConfigForRabbitmq(config.Rabbitmq),
		buildConfigForCompression(config.Compression),
		buildGraphiteRollup(config.GraphiteRollup),
		buildConfigForQueryMaskingRules(config.QueryMaskingRules),
		buildConfigForQueryCache(config.QueryCache),
		buildConfigForJdbcBridge(config.JdbcBridge),
	)
}

func buildConfigForMergeTree(mergeTree *cfg.ClickhouseConfig_MergeTree) string {
	return fmt.Sprintf(`
merge_tree {
			replicated_deduplication_window                           = %d
			replicated_deduplication_window_seconds                   = %d
			parts_to_delay_insert                                     = %d
			parts_to_throw_insert                                     = %d
			inactive_parts_to_delay_insert							  = %d
			inactive_parts_to_throw_insert							  = %d
			max_replicated_merges_in_queue                            = %d
			number_of_free_entries_in_pool_to_lower_max_size_of_merge = %d
			max_bytes_to_merge_at_min_space_in_pool                   = %d
			max_bytes_to_merge_at_max_space_in_pool 			      = %d
			min_bytes_for_wide_part 								  = %d
            min_rows_for_wide_part 									  = %d
            ttl_only_drop_parts 									  = %t
			allow_remote_fs_zero_copy_replication                     = %t
			merge_with_ttl_timeout                                    = %d
			merge_with_recompression_ttl_timeout                      = %d
			max_parts_in_total                                     	  = %d
			max_number_of_merges_with_ttl_in_pool                     = %d
			cleanup_delay_period                                      = %d
			number_of_free_entries_in_pool_to_execute_mutation		  = %d
			max_avg_part_size_for_too_many_parts 					  = %d
			min_age_to_force_merge_seconds 							  = %d
			min_age_to_force_merge_on_partition_only 				  = %t
			merge_selecting_sleep_ms 								  = %d
			merge_max_block_size 									  = %d
			check_sample_column_is_correct 							  = %t
			max_merge_selecting_sleep_ms 							  = %d
			max_cleanup_delay_period								  = %d
		}
`,
		mergeTree.ReplicatedDeduplicationWindow.GetValue(),
		mergeTree.ReplicatedDeduplicationWindowSeconds.GetValue(),
		mergeTree.PartsToDelayInsert.GetValue(),
		mergeTree.PartsToThrowInsert.GetValue(),
		mergeTree.InactivePartsToDelayInsert.GetValue(),
		mergeTree.InactivePartsToThrowInsert.GetValue(),
		mergeTree.MaxReplicatedMergesInQueue.GetValue(),
		mergeTree.NumberOfFreeEntriesInPoolToLowerMaxSizeOfMerge.GetValue(),
		mergeTree.MaxBytesToMergeAtMinSpaceInPool.GetValue(),
		mergeTree.MaxBytesToMergeAtMaxSpaceInPool.GetValue(),
		mergeTree.MinBytesForWidePart.GetValue(),
		mergeTree.MinRowsForWidePart.GetValue(),
		mergeTree.TtlOnlyDropParts.GetValue(),
		mergeTree.AllowRemoteFsZeroCopyReplication.GetValue(),
		mergeTree.MergeWithTtlTimeout.GetValue(),
		mergeTree.MergeWithRecompressionTtlTimeout.GetValue(),
		mergeTree.MaxPartsInTotal.GetValue(),
		mergeTree.MaxNumberOfMergesWithTtlInPool.GetValue(),
		mergeTree.CleanupDelayPeriod.GetValue(),
		mergeTree.NumberOfFreeEntriesInPoolToExecuteMutation.GetValue(),
		mergeTree.MaxAvgPartSizeForTooManyParts.GetValue(),
		mergeTree.MinAgeToForceMergeSeconds.GetValue(),
		mergeTree.MinAgeToForceMergeOnPartitionOnly.GetValue(),
		mergeTree.MergeSelectingSleepMs.GetValue(),
		mergeTree.MergeMaxBlockSize.GetValue(),
		mergeTree.CheckSampleColumnIsCorrect.GetValue(),
		mergeTree.MaxMergeSelectingSleepMs.GetValue(),
		mergeTree.MaxCleanupDelayPeriod.GetValue(),
	)
}

func buildConfigForKafka(kafka *cfg.ClickhouseConfig_Kafka) string {
	return fmt.Sprintf(`
kafka {
			security_protocol = "%s"
			sasl_mechanism    = "%s"
			sasl_username     = "%s"
			sasl_password     = "%s"
			debug             = "%s"
			auto_offset_reset = "%s"
		}
`,
		kafka.SecurityProtocol.String(),
		kafka.SaslMechanism.String(),
		kafka.SaslUsername,
		kafka.SaslPassword,
		kafka.Debug.String(),
		kafka.AutoOffsetReset.String(),
	)
}

func buildConfigForKafkaTopics(topics []*cfg.ClickhouseConfig_KafkaTopic) string {
	var result string

	for _, rawTopic := range topics {
		var optionalSettings string
		if rawTopic.Settings.EnableSslCertificateVerification != nil {
			optionalSettings += fmt.Sprintf("enable_ssl_certificate_verification = %t\n", rawTopic.Settings.EnableSslCertificateVerification.Value)
		}
		if rawTopic.Settings.MaxPollIntervalMs != nil {
			optionalSettings += fmt.Sprintf("max_poll_interval_ms = %d\n", rawTopic.Settings.MaxPollIntervalMs.Value)
		}
		if rawTopic.Settings.SessionTimeoutMs != nil {
			optionalSettings += fmt.Sprintf("session_timeout_ms = %d\n", rawTopic.Settings.SessionTimeoutMs.Value)
		}
		if rawTopic.Settings.Debug != cfg.ClickhouseConfig_Kafka_DEBUG_UNSPECIFIED {
			optionalSettings += fmt.Sprintf("debug = \"%s\"\n", rawTopic.Settings.Debug.String())
		}
		if rawTopic.Settings.AutoOffsetReset != cfg.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_UNSPECIFIED {
			optionalSettings += fmt.Sprintf("auto_offset_reset = \"%s\"\n", rawTopic.Settings.AutoOffsetReset.String())
		}
		result += fmt.Sprintf(`
kafka_topic {
	name = "%s"
	settings {
		security_protocol = "%s"
		sasl_mechanism    = "%s"
		sasl_username     = "%s"
		sasl_password     = "%s"
		%s
	}
}
`,
			rawTopic.Name,
			rawTopic.Settings.SecurityProtocol.String(),
			rawTopic.Settings.SaslMechanism.String(),
			rawTopic.Settings.SaslUsername,
			rawTopic.Settings.SaslPassword,
			optionalSettings,
		)
	}
	log.Printf("[DEBUG] result config = %v\n", result)
	return result
}

func buildConfigForRabbitmq(rabbitmq *cfg.ClickhouseConfig_Rabbitmq) string {
	return fmt.Sprintf(`
rabbitmq {
        username = "%s"
        password = "%s"
		vhost 	 = "%s"
}
`,
		rabbitmq.Username,
		rabbitmq.Password,
		rabbitmq.Vhost)
}

func buildConfigForCompression(compression []*cfg.ClickhouseConfig_Compression) string {
	var result string
	for _, v := range compression {
		result += fmt.Sprintf(`
compression {
        method 				= "%s"
        min_part_size 		= %d
		min_part_size_ratio = %f
}
`,
			v.Method.String(),
			v.MinPartSize,
			v.MinPartSizeRatio)
	}
	return result
}

func buildGraphiteRollup(graphiteRollup []*cfg.ClickhouseConfig_GraphiteRollup) string {
	var result string
	for _, v := range graphiteRollup {
		result += fmt.Sprintf(`
graphite_rollup {
        name = "%s"
        pattern {
          regexp   = "%s"
          function = "%s"
          retention {
            age       = %d
            precision = %d
          }
        }
		path_column_name    = "%s"
		time_column_name    = "%s"
		value_column_name   = "%s"
		version_column_name = "%s"
}
`,
			v.Name,
			v.Patterns[0].Regexp,
			v.Patterns[0].Function,
			v.Patterns[0].Retention[0].Age,
			v.Patterns[0].Retention[0].Precision,
			v.PathColumnName,
			v.TimeColumnName,
			v.ValueColumnName,
			v.VersionColumnName)
	}
	return result
}

func buildConfigForQueryMaskingRules(rules []*cfg.ClickhouseConfig_QueryMaskingRule) string {
	var result string
	for _, v := range rules {
		result += fmt.Sprintf(`
query_masking_rules {
        name 				= "%s"
        regexp 	        	= "%s"
		replace             = "%s"
}
`,
			v.Name,
			v.Regexp,
			v.Replace)
	}
	return result
}

func buildConfigForQueryCache(queryCache *cfg.ClickhouseConfig_QueryCache) string {
	return fmt.Sprintf(`
query_cache {
		max_size_in_bytes                           = %d
		max_entries                   				= %d
		max_entry_size_in_bytes                     = %d
		max_entry_size_in_rows                      = %d
}
`,
		queryCache.MaxSizeInBytes.GetValue(),
		queryCache.MaxEntries.GetValue(),
		queryCache.MaxEntrySizeInBytes.GetValue(),
		queryCache.MaxEntrySizeInRows.GetValue(),
	)
}

func buildConfigForJdbcBridge(jdbcBridge *cfg.ClickhouseConfig_JdbcBridge) string {
	return fmt.Sprintf(`
jdbc_bridge {
		host                    = "%s"
		port                    = %d
}
`,
		jdbcBridge.Host,
		jdbcBridge.Port.GetValue(),
	)
}

func testAccMDBClickHouseClusterConfigExpandUserParams(name, desc, environment string, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo" {
  depends_on = [
    yandex_storage_object.test_ml_model
  ]

  name           = "%s"
  description    = "%s"
  environment    = "%s"
  version        = "%s"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"

  labels = {
    test_key = "test_value"
  }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
	generate_password = "true"
    permission {
      database_name = "testdb"
    }
    settings {
	  max_concurrent_queries_for_user					 = 0
	  memory_profiler_step 								 = 4194304
	  memory_profiler_sample_probability				 = 0
	  insert_null_as_default							 = false
 	  allow_suspicious_low_cardinality_types			 = false
	  connect_timeout_with_failover						 = 50
	  allow_introspection_functions						 = false
	  async_insert										 = false
	  async_insert_threads								 = 16
	  wait_for_async_insert								 = false
 	  wait_for_async_insert_timeout						 = 1000
	  async_insert_max_data_size						 = 100000
	  async_insert_busy_timeout							 = 200
	  async_insert_stale_timeout						 = 1000
	  timeout_before_checking_execution_speed			 = 1000
	  cancel_http_readonly_queries_on_client_close		 = false
	  flatten_nested									 = false
	  format_regexp_skip_unmatched						 = false
	  format_regexp										 = "regexp1"
	  max_http_get_redirects							 = 0
	  max_final_threads                                  = 0
	  input_format_import_nested_json 				     = false
	  input_format_parallel_parsing 				     = false
	  max_read_buffer_size                               = 1048576
	  local_filesystem_read_method                       = "pread"
	  remote_filesystem_read_method 				     = "read"
	  insert_keeper_max_retries 						 = 21
	  max_temporary_data_on_disk_size_for_user 			 = 1048577
	  max_temporary_data_on_disk_size_for_query 		 = 1048578
	  max_parser_depth 									 = 1000
	  memory_overcommit_ratio_denominator 				 = 1048579
	  memory_overcommit_ratio_denominator_for_user 		 = 1048580
	  memory_usage_overcommit_max_wait_microseconds 	 = 1048581
	  log_query_threads                					 = false
	  max_insert_threads  								 = 10
	  use_hedged_requests 								 = false
	  idle_connection_timeout 							 = 300000
	  load_balancing 									 = "first_or_random"
	  prefer_localhost_replica 						     = true
	  date_time_input_format 							 = "best_effort"
	  date_time_output_format							 = "simple"
	  join_algorithm									 = ["hash", "auto"]
	  format_avro_schema_registry_url                     = "atest"
	  data_type_default_nullable                          = false
	  http_max_field_name_size                            = 2101
	  http_max_field_value_size                           = 2102
	  async_insert_use_adaptive_busy_timeout              = false
	  log_queries_probability                             = 0.5
	  log_processors_profiles                             = false
	  use_query_cache                                     = false
	  enable_reads_from_query_cache                       = false
	  enable_writes_to_query_cache                        = false
	  query_cache_min_query_runs                          = 2201
	  query_cache_min_query_duration                      = 2202
	  query_cache_ttl                                     = 2203
	  query_cache_max_entries                             = 2204
	  query_cache_max_size_in_bytes                       = 2205
	  query_cache_tag                                     = "qtest"
	  query_cache_share_between_users                     = false
	  ignore_materialized_views_with_dropped_target_table = false
	  enable_analyzer                                     = false
	  s3_use_adaptive_timeouts                            = false
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]
  service_account_id = "${yandex_iam_service_account.sa.id}"

  timeouts {
	create = "1h"
	update = "1h"
	delete = "30m"
  }
}
`, name, desc, environment, chVersion)
}

func testAccMDBClickHouseClusterConfigExpandUserParamsUpdated(name, desc, environment string, bucket string, randInt int) string {
	return fmt.Sprintf(clickHouseVPCDependencies+clickhouseObjectStorageDependencies(bucket, randInt)+`
resource "yandex_mdb_clickhouse_cluster" "foo" {
  depends_on = [
    yandex_storage_object.test_ml_model
  ]

  name           = "%s"
  description    = "%s"
  environment    = "%s"
  version        = "%s"
  network_id     = "${yandex_vpc_network.mdb-ch-test-net.id}"
  admin_password = "strong_password"

  labels = {
    test_key = "test_value"
  }

  clickhouse {
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }
  }

  database {
    name = "testdb"
  }

  user {
    name     = "john"
	generate_password = "true"
    permission {
      database_name = "testdb"
    }
    settings {
	  max_concurrent_queries_for_user					 = 1
	  memory_profiler_step 								 = 4194301
	  memory_profiler_sample_probability				 = 1
	  insert_null_as_default							 = true
 	  allow_suspicious_low_cardinality_types			 = true
	  connect_timeout_with_failover						 = 51
	  allow_introspection_functions						 = true
	  async_insert										 = true
	  async_insert_threads								 = 17
	  wait_for_async_insert								 = true
 	  wait_for_async_insert_timeout						 = 2000
	  async_insert_max_data_size						 = 100001
	  async_insert_busy_timeout							 = 201
	  async_insert_stale_timeout						 = 1001
	  timeout_before_checking_execution_speed			 = 2000
	  cancel_http_readonly_queries_on_client_close		 = true
	  flatten_nested									 = true
	  format_regexp_skip_unmatched						 = true
	  format_regexp										 = "regexp2"
	  max_http_get_redirects							 = 1
	  max_final_threads                                  = 1
	  input_format_import_nested_json 				     = true
	  input_format_parallel_parsing 				     = true
	  max_read_buffer_size                               = 1048578
	  local_filesystem_read_method                       = "read"
	  remote_filesystem_read_method 				     = "threadpool"
	  insert_keeper_max_retries 						 = 42
	  max_temporary_data_on_disk_size_for_user 			 = 2048577
	  max_temporary_data_on_disk_size_for_query 		 = 2048578
	  max_parser_depth 									 = 2000
	  memory_overcommit_ratio_denominator 				 = 2048579
	  memory_overcommit_ratio_denominator_for_user 		 = 2048580
	  memory_usage_overcommit_max_wait_microseconds 	 = 2048581
	  log_query_threads                					 = true
	  max_insert_threads  								 = 0
	  use_hedged_requests 								 = true
	  idle_connection_timeout 							 = 500000
	  load_balancing 									 = "nearest_hostname"
	  prefer_localhost_replica 						     = false
	  date_time_input_format 							 = "basic"
	  date_time_output_format							 = "iso"
	  join_algorithm									 = ["parallel_hash"]
	  format_avro_schema_registry_url                     = "atest1"
	  data_type_default_nullable                          = true
	  http_max_field_name_size                            = 3101
	  http_max_field_value_size                           = 3102
	  async_insert_use_adaptive_busy_timeout              = true
	  log_queries_probability                             = 0.6
	  log_processors_profiles                             = true
	  use_query_cache                                     = true
	  enable_reads_from_query_cache                       = true
	  enable_writes_to_query_cache                        = true
	  query_cache_min_query_runs                          = 3201
	  query_cache_min_query_duration                      = 3202
	  query_cache_ttl                                     = 3203
	  query_cache_max_entries                             = 3204
	  query_cache_max_size_in_bytes                       = 3205
	  query_cache_tag                                     = "qtest1"
	  query_cache_share_between_users                     = true
	  ignore_materialized_views_with_dropped_target_table = true
	  enable_analyzer                                     = true
	  s3_use_adaptive_timeouts                            = true
    }
  }

  host {
    type      = "CLICKHOUSE"
    zone      = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.mdb-ch-test-subnet-d.id}"
  }

  security_group_ids = ["${yandex_vpc_security_group.mdb-ch-test-sg-x.id}"]
  service_account_id = "${yandex_iam_service_account.sa.id}"
}
`, name, desc, environment, chVersion)
}

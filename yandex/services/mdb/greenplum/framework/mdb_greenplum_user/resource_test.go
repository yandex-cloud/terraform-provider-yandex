package mdb_greenplum_user_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
)

const (
	mgUserResourceNameAlice = "yandex_mdb_greenplum_user.alice"
	mgUserResourceNameBob   = "yandex_mdb_greenplum_user.bob"

	VPCDependencies = `
	resource "yandex_vpc_network" "foo" {}
	
	resource "yandex_vpc_subnet" "foo" {
	  zone           = "ru-central1-a"
	  network_id     = yandex_vpc_network.foo.id
	  v4_cidr_blocks = ["10.1.0.0/24"]
	}
	`
)

// TestMain - add sweepers flag to the go test command
// important for sweepers run.
func TestMain(m *testing.M) {
	resource.TestMain(m)
}

// Test that a Greenplum User can be created, updated and destroyed
func TestAccMDBGreenplumUser_full(t *testing.T) {
	t.Parallel()
	clusterName := acctest.RandomWithPrefix("tf-greenplum-user")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBGreenplumUserConfigStep1(clusterName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "name", "alice"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "resource_group", "some_group2"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_discard", "true"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_mode", "SESSION"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_size", "10"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_client_idle_timeout", "60"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_idle_in_transaction_timeout", "120"),
				),
			},
			mdbGreenplumUserImportStep(mgUserResourceNameAlice),
			{
				Config: testAccMDBGreenplumUserConfigStep2(clusterName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "name", "bob"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "resource_group", "some_group2"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_discard", "false"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_mode", "TRANSACTION"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_size", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_client_idle_timeout", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_idle_in_transaction_timeout", "0"),
				),
			},
			mdbGreenplumUserImportStep(mgUserResourceNameAlice),
			mdbGreenplumUserImportStep(mgUserResourceNameBob),
			{
				Config:   testAccMDBGreenplumUserSettingsConfig(clusterName, "", "", "mysecureP@ssw0rd"),
				PlanOnly: true,
			},
			{
				Config: testAccMDBGreenplumUserSettingsConfig(clusterName, "", "", "rotatedP@ssw0rd"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_discard", "true"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_mode", "SESSION"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_size", "10"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_client_idle_timeout", "60"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_idle_in_transaction_timeout", "120"),

					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_discard", "false"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_mode", "TRANSACTION"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_size", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_client_idle_timeout", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_idle_in_transaction_timeout", "0"),
				),
			},
			{
				Config:   testAccMDBGreenplumUserSettingsConfig(clusterName, "settings = {}", "settings = {}", "rotatedP@ssw0rd"),
				PlanOnly: true,
			},
			{
				Config: testAccMDBGreenplumUserSettingsConfig(clusterName, "settings = {}", "settings = {}", "emptySettingsP@ssw0rd"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_discard", "true"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_mode", "SESSION"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_size", "10"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_client_idle_timeout", "60"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_idle_in_transaction_timeout", "120"),

					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_discard", "false"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_mode", "TRANSACTION"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_size", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_client_idle_timeout", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "settings.pool_idle_in_transaction_timeout", "0"),
				),
			},
			{
				Config:   testAccMDBGreenplumUserSettingsConfig(clusterName, "settings = {}", "settings = {}", "emptySettingsP@ssw0rd"),
				PlanOnly: true,
			},
			mdbGreenplumUserImportStep(mgUserResourceNameAlice),
			mdbGreenplumUserImportStep(mgUserResourceNameBob),
			{
				Config: testAccMDBGreenplumUserConfigStep3(clusterName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "name", "alice"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "resource_group", "some_group1"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_discard", "false"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_mode", "TRANSACTION"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_size", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_client_idle_timeout", "0"),
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "settings.pool_idle_in_transaction_timeout", "0"),
				),
			},
			mdbGreenplumUserImportStep(mgUserResourceNameAlice),
		},
	})
}

func TestAccMDBGreenplumUser_settingsDefaults(t *testing.T) {
	t.Parallel()
	clusterName := acctest.RandomWithPrefix("tf-greenplum-user")
	config := testAccMDBGreenplumUserSettingsConfig(clusterName, "", "settings = {}", "mysecureP@ssw0rd")
	bobImport := mdbGreenplumUserImportStep(mgUserResourceNameBob)
	// The API cannot distinguish settings = {} from omitted settings on import.
	// Ignore only the object count and still verify every pool setting.
	bobImport.ImportStateVerifyIgnore = append(bobImport.ImportStateVerifyIgnore, "settings.%")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(mgUserResourceNameAlice, "name", "alice"),
					resource.TestCheckResourceAttr(mgUserResourceNameBob, "name", "bob"),
					// No user override: the service inherits the cluster setting.
					resource.TestCheckNoResourceAttr(mgUserResourceNameAlice, "settings.pool_discard"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameAlice, "settings.pool_mode"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameAlice, "settings.pool_size"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameAlice, "settings.pool_client_idle_timeout"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameAlice, "settings.pool_idle_in_transaction_timeout"),

					resource.TestCheckNoResourceAttr(mgUserResourceNameBob, "settings.pool_discard"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameBob, "settings.pool_mode"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameBob, "settings.pool_size"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameBob, "settings.pool_client_idle_timeout"),
					resource.TestCheckNoResourceAttr(mgUserResourceNameBob, "settings.pool_idle_in_transaction_timeout"),
				),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
			mdbGreenplumUserImportStep(mgUserResourceNameAlice),
			bobImport,
		},
	})
}

func mdbGreenplumUserImportStep(name string) resource.TestStep {
	return resource.TestStep{
		ResourceName:      name,
		ImportState:       true,
		ImportStateVerify: true,
		ImportStateVerifyIgnore: []string{
			"password",            // password is not returned
			"password_wo_version", // write-only password versions are not returned
		},
	}
}

func testAccMDBGreenplumUserConfigStep0(name string) string {
	return fmt.Sprintf(VPCDependencies+`
resource "yandex_mdb_greenplum_cluster_v2" "foo" {
    depends_on = [yandex_vpc_subnet.foo]

	name        = "%s"
	description = "greenplum User Terraform Test"
  	folder_id   = "%s"
	environment = "PRESTABLE"
	network_id  = yandex_vpc_network.foo.id

	segment_host_count = 2
	segment_in_host = 2

    config = {
	    zone_id = "ru-central1-a"
    }
	cluster_config = {
		assign_public_ip = false
		backup_window_start = {
		  hours   = 1
		  minutes = 30
		}
	}
	
	labels = { test_key_create : "test_value_create" }
	
	master_host_count = 2
	
	master_config = {
		resources = {
			resource_preset_id = "s2.micro"
			disk_size          = 24
			disk_type_id       = "network-ssd"
		}
	}
	segment_config = {
		resources = {
			resource_preset_id = "s2.small"
			disk_size          = 24
			disk_type_id       = "network-ssd"
		}
	}
	
	user_name     = "user1"
	user_password = "mysecurepassword"

    cloud_storage = {
        enable = false
    }
}

resource "yandex_mdb_greenplum_resource_group" "some_group1" {
	cluster_id     = yandex_mdb_greenplum_cluster_v2.foo.id
	name           = "some_group1"
	cpu_rate_limit = 25
}

resource "yandex_mdb_greenplum_resource_group" "some_group2" {
	cluster_id     = yandex_mdb_greenplum_cluster_v2.foo.id
	name           = "some_group2"
	cpu_rate_limit = 25
}
`, name, test.GetExampleFolderID())
}

// Create cluster, user and database
func testAccMDBGreenplumUserConfigStep1(name string) string {
	return testAccMDBGreenplumUserConfigStep0(name) + `
resource "yandex_mdb_greenplum_user" "alice" {
	cluster_id     = yandex_mdb_greenplum_cluster_v2.foo.id
	name           = "alice"
	password       = "mysecureP@ssw0rd"
	resource_group = yandex_mdb_greenplum_resource_group.some_group2.name
	settings = {
		pool_mode                        = "SESSION"
		pool_size                        = 10
		pool_client_idle_timeout         = 60
		pool_idle_in_transaction_timeout = 120
		pool_discard                     = true
	}
	depends_on = [yandex_mdb_greenplum_resource_group.some_group2]
}`
}

// Create another user and give resource_group
func testAccMDBGreenplumUserConfigStep2(name string) string {
	return testAccMDBGreenplumUserSettingsConfig(name, `settings = { pool_discard = true, pool_mode = "SESSION", pool_size = 10, pool_client_idle_timeout = 60, pool_idle_in_transaction_timeout = 120 }`, `settings = { pool_discard = false, pool_mode = "TRANSACTION", pool_size = 0, pool_client_idle_timeout = 0, pool_idle_in_transaction_timeout = 0 }`, "mysecureP@ssw0rd")
}

func testAccMDBGreenplumUserSettingsConfig(name, aliceSettings, bobSettings, password string) string {
	return testAccMDBGreenplumUserConfigStep0(name) + fmt.Sprintf(`
resource "yandex_mdb_greenplum_user" "alice" {
	cluster_id = yandex_mdb_greenplum_cluster_v2.foo.id
	name       = "alice"
	password   = %q
	resource_group = yandex_mdb_greenplum_resource_group.some_group2.name
	%s
	depends_on = [yandex_mdb_greenplum_resource_group.some_group2]
}
resource "yandex_mdb_greenplum_user" "bob" {
	cluster_id = yandex_mdb_greenplum_cluster_v2.foo.id
	name       = "bob"
	password   = %q
	resource_group = yandex_mdb_greenplum_resource_group.some_group2.name
	%s
	depends_on = [yandex_mdb_greenplum_resource_group.some_group2]
}`, password, aliceSettings, password, bobSettings)
}

// Change Alice's resource_group
func testAccMDBGreenplumUserConfigStep3(name string) string {
	return testAccMDBGreenplumUserConfigStep0(name) + `
resource "yandex_mdb_greenplum_user" "alice" {
	cluster_id = yandex_mdb_greenplum_cluster_v2.foo.id
	name       = "alice"
	password   = "mysecureP@ssw0rd"
	resource_group = yandex_mdb_greenplum_resource_group.some_group1.name
	settings = {
		pool_mode                        = "TRANSACTION"
		pool_size                        = 0
		pool_client_idle_timeout         = 0
		pool_idle_in_transaction_timeout = 0
		pool_discard                     = false
	}
	depends_on = [yandex_mdb_greenplum_resource_group.some_group1]
}`
}

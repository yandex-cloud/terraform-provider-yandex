package acceptance

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	postgresqlsdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/postgresql/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
)

const (
	pgDatabaseResourceName  = "yandex_mdb_postgresql_database.testdb"
	pgDatabaseResourceName1 = "yandex_mdb_postgresql_database.testdb1"
)

// Test that a PostgreSQL Database can be created, updated and destroyed
func TestAccMDBPostgreSQLDatabase_full(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	clusterName := acctest.RandomWithPrefix("tf-postgresql-database")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBPostgreSQLDatabaseConfigStep1(clusterName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "name", "testdb"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "owner", "alice"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "lc_collate", "en_US.UTF-8"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "lc_type", "en_US.UTF-8"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "deletion_protection", "unspecified"),
					suite.testAccCheckMDBPostgreSQLClusterHasDatabase(t, "testdb", make([]string, 0)),
				),
			},
			mdbPostgreSQLDatabaseImportStep(pgDatabaseResourceName),
			{
				Config: testAccMDBPostgreSQLDatabaseConfigStep2(clusterName),
				Check: resource.ComposeAggregateTestCheckFunc(
					suite.testAccCheckMDBPostgreSQLClusterHasDatabase(t, "renamed_testdb", make([]string, 0)),
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "deletion_protection", "true"),
				),
			},
			mdbPostgreSQLDatabaseImportStep(pgDatabaseResourceName),
			{
				Config: testAccMDBPostgreSQLDatabaseConfigStep3(clusterName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "name", "testdb"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName, "deletion_protection", "false"),
					suite.testAccCheckMDBPostgreSQLClusterHasDatabase(t, "testdb", []string{"uuid-ossp", "xml2"}),
				),
			},
			mdbPostgreSQLDatabaseImportStep(pgDatabaseResourceName),
			{
				Config: testAccMDBPostgreSQLDatabaseConfigStep4(clusterName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(pgDatabaseResourceName1, "name", "testdb1"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName1, "owner", "alice"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName1, "template_db", "testdb"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName1, "lc_collate", "en_US.UTF-8"),
					resource.TestCheckResourceAttr(pgDatabaseResourceName1, "lc_type", "en_US.UTF-8"),
					suite.testAccCheckMDBPostgreSQLClusterHasDatabase(t, "testdb1", []string{"uuid-ossp", "xml2"}),
				),
			},
			mdbPostgreSQLDatabaseImportStep(pgDatabaseResourceName1),
			{
				Config: testAccMDBPostgreSQLDatabaseConfigStep5(clusterName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(pgDatabaseResourceName1, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(pgDatabaseResourceName1, "owner", "bob"),
					suite.testAccCheckMDBPostgreSQLDatabaseHasOwner(t, "testdb1", "bob"),
				),
			},
			mdbPostgreSQLDatabaseImportStep(pgDatabaseResourceName1),
		},
	})
}

func mdbPostgreSQLDatabaseImportStep(name string) resource.TestStep {
	return resource.TestStep{
		ResourceName:      name,
		ImportState:       true,
		ImportStateVerify: true,
	}
}

func (suite testSuite) testAccLoadPostgreSQLDatabase(s *terraform.State, dbname string) (*postgresql.Database, error) {
	rs, ok := s.RootModule().Resources[pgResourceFoo]

	if !ok {
		return nil, fmt.Errorf("resource %q not found", pgDatabaseResourceName)
	}
	if rs.Primary.ID == "" {
		return nil, fmt.Errorf("no ID is set")
	}

	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return nil, configErr
	}

	return postgresqlsdk.NewDatabaseClient(config.SDK).Get(context.Background(), &postgresql.GetDatabaseRequest{
		ClusterId:    rs.Primary.ID,
		DatabaseName: dbname,
	})
}

func (suite testSuite) testAccCheckMDBPostgreSQLClusterHasDatabase(t *testing.T, dbname string, extensions []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		db, err := suite.testAccLoadPostgreSQLDatabase(s, dbname)
		if err != nil {
			return err
		}
		actual := []string{}
		for _, ext := range db.Extensions {
			actual = append(actual, ext.Name)
		}
		assert.Equal(t, actual, extensions)
		return nil
	}
}

func (suite testSuite) testAccCheckMDBPostgreSQLDatabaseHasOwner(t *testing.T, dbname string, owner string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		db, err := suite.testAccLoadPostgreSQLDatabase(s, dbname)
		if err != nil {
			return err
		}
		assert.Equal(t, owner, db.Owner)
		return nil
	}
}

func testAccMDBPostgreSQLDatabaseConfigStep0(name string) string {
	return fmt.Sprintf(pgVPCDependencies+`
resource "yandex_mdb_postgresql_cluster" "foo" {
	name        = "%s"
	description = "PostgreSQL Database Terraform Test"
	environment = "PRODUCTION"
	network_id  = "${yandex_vpc_network.mdb-pg-test-net.id}"

	config {
	    version = "%s"
	    resources {
		  resource_preset_id = "s2.micro"
		  disk_size          = 10
		  disk_type_id       = "network-ssd"
	    }
	}

	host {
		name      = "a"
		zone      = "ru-central1-d"
		subnet_id  = yandex_vpc_subnet.mdb-pg-test-subnet-d.id
	  }
}

resource "yandex_mdb_postgresql_user" "alice" {
	cluster_id = yandex_mdb_postgresql_cluster.foo.id
	name       = "alice"
	password   = "mysecurepassword"
}

resource "yandex_mdb_postgresql_user" "bob" {
	cluster_id = yandex_mdb_postgresql_cluster.foo.id
	name       = "bob"
	password   = "mysecurepassword"
}
`, name, postgresqlLatestVersion)
}

// Create database
func testAccMDBPostgreSQLDatabaseConfigStep1(name string) string {
	return testAccMDBPostgreSQLDatabaseConfigStep0(name) + `
resource "yandex_mdb_postgresql_database" "testdb" {
	cluster_id = yandex_mdb_postgresql_cluster.foo.id
	name       = "testdb"
	owner      = yandex_mdb_postgresql_user.alice.name
	lc_collate = "en_US.UTF-8"
	lc_type    = "en_US.UTF-8"
}
`
}

// Database rename is not supported yet
func testAccMDBPostgreSQLDatabaseConfigStep2(name string) string {
	return testAccMDBPostgreSQLDatabaseConfigStep0(name) + `
resource "yandex_mdb_postgresql_database" "testdb" {
	cluster_id 			= yandex_mdb_postgresql_cluster.foo.id
	name       			= "renamed_testdb"
	owner      			= yandex_mdb_postgresql_user.alice.name
	lc_collate 			= "en_US.UTF-8"
	lc_type    			= "en_US.UTF-8"
	deletion_protection = "true"
}
`
}

// Extensions change works
func testAccMDBPostgreSQLDatabaseConfigStep3(name string) string {
	return testAccMDBPostgreSQLDatabaseConfigStep0(name) + `
resource "yandex_mdb_postgresql_database" "testdb" {
	cluster_id 			= yandex_mdb_postgresql_cluster.foo.id
	name       			= "testdb"
	owner      			= yandex_mdb_postgresql_user.alice.name
	lc_collate 			= "en_US.UTF-8"
	lc_type    			= "en_US.UTF-8"
	deletion_protection = "false"

	extension {
		name    = "uuid-ossp"
	}
	extension {
		name    = "xml2"
	}
}
`
}

// Create database with template_db
func testAccMDBPostgreSQLDatabaseConfigStep4(name string) string {
	return testAccMDBPostgreSQLDatabaseConfigStep0(name) + `
resource "yandex_mdb_postgresql_database" "testdb1" {
	cluster_id  = yandex_mdb_postgresql_cluster.foo.id
	name        = "testdb1"
	template_db = "testdb"
	owner       = yandex_mdb_postgresql_user.alice.name
	lc_collate  = "en_US.UTF-8"
	lc_type     = "en_US.UTF-8"

	extension {
		name    = "uuid-ossp"
	}
	extension {
		name    = "xml2"
	}
}
` + `
resource "yandex_mdb_postgresql_database" "testdb" {
	cluster_id = yandex_mdb_postgresql_cluster.foo.id
	name       = "testdb"
	owner      = yandex_mdb_postgresql_user.alice.name
	lc_collate = "en_US.UTF-8"
	lc_type    = "en_US.UTF-8"
	deletion_protection = "false"
}
`
}

// Owner change works in place, without database recreation
func testAccMDBPostgreSQLDatabaseConfigStep5(name string) string {
	return testAccMDBPostgreSQLDatabaseConfigStep0(name) + `
resource "yandex_mdb_postgresql_database" "testdb1" {
	cluster_id  = yandex_mdb_postgresql_cluster.foo.id
	name        = "testdb1"
	template_db = "testdb"
	owner       = yandex_mdb_postgresql_user.bob.name
	lc_collate  = "en_US.UTF-8"
	lc_type     = "en_US.UTF-8"

	extension {
		name    = "uuid-ossp"
	}
	extension {
		name    = "xml2"
	}
}
` + `
resource "yandex_mdb_postgresql_database" "testdb" {
	cluster_id = yandex_mdb_postgresql_cluster.foo.id
	name       = "testdb"
	owner      = yandex_mdb_postgresql_user.alice.name
	lc_collate = "en_US.UTF-8"
	lc_type    = "en_US.UTF-8"
	deletion_protection = "false"
}
`
}

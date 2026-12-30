package mdb_greenplum_cluster_v2_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	greenplumsdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/greenplum/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/greenplum/v1"

	"github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
)

const gpVPCDependencies = `
resource "yandex_vpc_network" "mdb-gp-test-net" {}

resource "yandex_vpc_subnet" "mdb-gp-test-subnet-a" {
  zone           = "ru-central1-a"
  network_id     = yandex_vpc_network.mdb-gp-test-net.id
  v4_cidr_blocks = ["10.1.0.0/24"]
}
`

func TestAccMDBGreenplumClusterV2_full(t *testing.T) {
	t.Parallel()

	clusterName := acctest.RandomWithPrefix("tf-greenplum-cluster")
	clusterDesc := "Test Greenplum Cluster"
	updatedDesc := "Updated Test Greenplum Cluster"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testhelpers.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckYandexMdbGreenplumClusterV2Destroy(t, s) },
		Steps: []resource.TestStep{
			// Test basic creation
			{
				Config: testAccResourceYandexMdbGreenplumClusterV2_basic(clusterName, clusterDesc),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "cluster_config.pool.pool_discard", "true"),
					testAccCheckYandexMdbGreenplumClusterV2Exists(t, "yandex_mdb_greenplum_cluster_v2.test", clusterName),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "name", clusterName),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "description", clusterDesc),
					resource.TestCheckResourceAttrSet("yandex_mdb_greenplum_cluster_v2.test", "folder_id"),
					resource.TestCheckResourceAttrSet("yandex_mdb_greenplum_cluster_v2.test", "created_at"),
					testAccCheckYandexMdbGreenplumClusterV2HasCloudStorage(t, "yandex_mdb_greenplum_cluster_v2.test", true),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "config.access.trino", "true"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "cluster_config.greenplum_config.log_statement", "MOD"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "segment_host_count", "2"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "segment_in_host", "1"),
				),
			},
			// Test import
			{
				ResourceName:      "yandex_mdb_greenplum_cluster_v2.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"restore",                  // restore is write-only
					"user_password",            // user_password is not returned
					"user_password_wo_version", // write-only password versions are not returned
				},
			},
			{
				Config:   strings.Replace(testAccResourceYandexMdbGreenplumClusterV2_basic(clusterName, clusterDesc), "      pool_discard = true\n", "", 1),
				PlanOnly: true,
			},
			// Test update with background activities and segment configuration (Update + Expand)
			{
				Config: testAccResourceYandexMdbGreenplumClusterV2_updated(clusterName, updatedDesc) + `
data "yandex_mdb_greenplum_cluster_v2" "test" {
  id = yandex_mdb_greenplum_cluster_v2.test.id
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "cluster_config.pool.pool_discard", "false"),
					resource.TestCheckResourceAttr("data.yandex_mdb_greenplum_cluster_v2.test", "cluster_config.pool.pool_discard", "false"),
					testAccCheckYandexMdbGreenplumClusterV2Exists(t, "yandex_mdb_greenplum_cluster_v2.test", clusterName),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "description", updatedDesc),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "cluster_config.background_activities.analyze_and_vacuum.analyze_timeout", "10800"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "cluster_config.background_activities.analyze_and_vacuum.vacuum_timeout", "10800"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "config.access.trino", "false"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "cluster_config.greenplum_config.log_statement", "ALL"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "segment_host_count", "4"),
					resource.TestCheckResourceAttr("yandex_mdb_greenplum_cluster_v2.test", "segment_in_host", "2"),
				),
			},
			// Test import
			{
				ResourceName:      "yandex_mdb_greenplum_cluster_v2.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"restore",                  // restore is write-only
					"user_password",            // user_password is not returned
					"user_password_wo_version", // write-only password versions are not returned
				},
			},
		},
	})
}

func testAccResourceYandexMdbGreenplumClusterV2_basic(name, desc string) string {
	return fmt.Sprintf(gpVPCDependencies+`
resource "yandex_mdb_greenplum_cluster_v2" "test" {
  depends_on = [yandex_vpc_subnet.mdb-gp-test-subnet-a]
  
  name        = "%s"
  description = "%s"
  folder_id   = "%s"
  environment = "PRESTABLE"

  segment_host_count = 2
  segment_in_host   = 1

  user_name = "testuser"
  user_password = "test-user-password"
  network_id = yandex_vpc_network.mdb-gp-test-net.id

  cluster_config = {
    pool = {
      pool_discard = true
    }
    assign_public_ip = true
    backup_window_start = {
      hours   = 1
      minutes = 30
    }
    greenplum_config = {
      log_statement = "MOD"
    }
  }

  config = {
	zone_id = "ru-central1-a"
	access = {
	  trino = true
	}
  }

  master_config = {
    resources = {
      resource_preset_id = "s2.small"
      disk_type_id       = "network-ssd"
      disk_size          = 10
    }
  }

  segment_config = {
    resources = {
      resource_preset_id = "s2.small"
      disk_type_id       = "network-ssd"
      disk_size          = 10
    }
  }

  cloud_storage = {
    enable = true
  }
}
`, name, desc, testhelpers.GetExampleFolderID())
}

func testAccResourceYandexMdbGreenplumClusterV2_updated(name, desc string) string {
	return fmt.Sprintf(gpVPCDependencies+`
resource "yandex_mdb_greenplum_cluster_v2" "test" {
  depends_on = [yandex_vpc_subnet.mdb-gp-test-subnet-a]

  name        = "%s"
  description = "%s"
  folder_id   = "%s"
  environment = "PRESTABLE"

  segment_host_count = 4
  segment_in_host   = 2

  user_name = "testuser"
  user_password = "test-user-password"
  network_id = yandex_vpc_network.mdb-gp-test-net.id

  cluster_config = {
    pool = {
      pool_discard = false
    }
    assign_public_ip = true
    backup_window_start = {
      hours   = 1
      minutes = 30
    }
    greenplum_config = {
      log_statement = "ALL"
    }
    
    background_activities = {
      analyze_and_vacuum = {
        analyze_timeout = 10800
        vacuum_timeout  = 10800
        start = {
          hours   = 2
          minutes = 0
        }
      }
      
      query_killer_scripts = {
        idle = {
          enable       = true
          max_age      = 3600
          ignore_users = ["monitoring"]
        }
        idle_in_transaction = {
          enable       = true
          max_age      = 1800
          ignore_users = ["admin"]
        }
        long_running = {
          enable       = true
          max_age      = 7200
          ignore_users = ["dba"]
        }
      }
    }
  }

  config = {
	zone_id = "ru-central1-a"
	access = {
	  trino = false
	}
  }

  master_config = {
    resources = {
      resource_preset_id = "s2.small"
      disk_type_id       = "network-ssd"
      disk_size          = 10
    }
  }

  segment_config = {
    resources = {
      resource_preset_id = "s2.small"
      disk_type_id       = "network-ssd"
      disk_size          = 10
    }
  }

  cloud_storage = {
    enable = true
  }
}
`, name, desc, testhelpers.GetExampleFolderID())
}

func testAccCheckYandexMdbGreenplumClusterV2Destroy(t *testing.T, s *terraform.State) error {
	config := testhelpers.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_mdb_greenplum_cluster_v2" {
			continue
		}

		_, err := greenplumsdk.NewClusterClient(config.SDKv2).Get(context.Background(), &greenplum.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("Greenplum Cluster still exists: %s", rs.Primary.ID)
		}
	}

	return nil
}

func testAccCheckYandexMdbGreenplumClusterV2Exists(t *testing.T, n string, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		// Note: Since testhelpers doesn't have Greenplum-specific functions,
		// we'll need to implement the exists check using generic provider methods
		// This is a placeholder - actual implementation would depend on available helpers
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := testhelpers.ProviderConfig(t)
		cluster, err := greenplumsdk.NewClusterClient(config.SDKv2).Get(context.Background(), &greenplum.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if cluster.Name != name {
			return fmt.Errorf("Greenplum Cluster name is wrong: expected %s, got %s", name, cluster.Name)
		}

		return nil
	}
}

func testAccCheckYandexMdbGreenplumClusterV2HasCloudStorage(t *testing.T, n string, enabled bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		// Note: Since testhelpers doesn't have Greenplum-specific functions,
		// we'll need to implement the cloud storage check using generic provider methods
		// This is a placeholder - actual implementation would depend on available helpers
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := testhelpers.ProviderConfig(t)
		cluster, err := greenplumsdk.NewClusterClient(config.SDKv2).Get(context.Background(), &greenplum.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if cluster.CloudStorage == nil {
			return fmt.Errorf("Cloud storage config is missing")
		}

		if cluster.CloudStorage.Enable != enabled {
			return fmt.Errorf("Cloud storage enable flag is wrong: expected %v, got %v", enabled, cluster.CloudStorage.Enable)
		}

		return nil
	}
}

package metastore_cluster_test

import terraform "github.com/hashicorp/terraform-plugin-testing/terraform"

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
)

func TestAccDataSourceMDBMetastoreCluster_basic(t *testing.T) {
	t.Parallel()

	randSuffix := fmt.Sprintf("%d", acctest.RandInt())
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testhelpers.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckMetastoreClusterDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: metastoreDatasourceClusterConfig(t, randSuffix, true),
				Check:  datasourceTestCheckComposeFunc(t, randSuffix),
			},
			{
				Config: metastoreDatasourceClusterConfig(t, randSuffix, false),
				Check:  datasourceTestCheckComposeFunc(t, randSuffix),
			},
		},
	})
}

func metastoreDatasourceClusterConfig(t *testing.T, randSuffix string, byID bool) string {
	resource := metastoreClusterConfig(t, metastoreClusterConfigParams{
		RandSuffix:        randSuffix,
		FolderID:          os.Getenv("YC_FOLDER_ID"),
		FolderIDSpecified: true,
		Labels: map[string]string{
			"label": "value",
		},
		MaintenanceWindow: &MaintenanceWindow{
			Type: "WEEKLY",
			Day:  "MON",
			Hour: 2,
		},
		DeletionProtection: newOptional(false),
		Description:        newOptional("description"),
		SGIDsSpecified:     newOptional(true),
		SubnetIDVar:        "yandex_vpc_subnet.metastore-d.id",
		ResourcePreset:     "c2-m4",
		Version:            newOptional("3.1"),
		WarehouseConfig: &WarehouseConfigTestParams{
			Bucket: fmt.Sprintf("metastore-wh-%s", randSuffix),
		},
	})

	var datasource string
	if byID {
		datasource = `
data "yandex_metastore_cluster" "metastore_cluster" {
  id = yandex_metastore_cluster.metastore_cluster.id
}`
	} else {
		datasource = `
data "yandex_metastore_cluster" "metastore_cluster" {
  name = yandex_metastore_cluster.metastore_cluster.name
}`
	}

	return fmt.Sprintf("%s\n%s", resource, datasource)
}

func datasourceTestCheckComposeFunc(t *testing.T, randSuffix string) resource.TestCheckFunc {
	folderID := os.Getenv("YC_FOLDER_ID")
	return resource.ComposeTestCheckFunc(
		testAccCheckMetastoreExists(t, "data.yandex_metastore_cluster.metastore_cluster", nil),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "name", fmt.Sprintf("metastore-%s", randSuffix)),
		resource.TestCheckResourceAttrSet("data.yandex_metastore_cluster.metastore_cluster", "service_account_id"),
		resource.TestCheckResourceAttrSet("data.yandex_metastore_cluster.metastore_cluster", "subnet_ids.0"),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "cluster_config.resource_preset_id", "c2-m4"),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "deletion_protection", "false"),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "maintenance_window.type", "WEEKLY"),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "maintenance_window.day", "MON"),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "maintenance_window.hour", "2"),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "description", "description"),
		resource.TestCheckResourceAttrSet("data.yandex_metastore_cluster.metastore_cluster", "security_group_ids.0"),
		resource.TestCheckResourceAttr("data.yandex_metastore_cluster.metastore_cluster", "folder_id", folderID),
	)
}

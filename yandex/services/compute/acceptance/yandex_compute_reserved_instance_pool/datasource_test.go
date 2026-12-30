package yandex_compute_reserved_instance_pool_test

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	computesdk "github.com/yandex-cloud/go-sdk/v2/services/compute/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
)

func TestAccComputeReservedInstancePool_byID(t *testing.T) {
	instanceReservedPoolName := acctest.RandomWithPrefix("tf-instance-reserved-pool")
	cfg := testAccDataSourceReservedInstancePool(instanceReservedPoolName)

	dataPath := "data.yandex_compute_reserved_instance_pool.pool_data"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckReservedInstancePoolDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(dataPath, "id"),
					testAccDataReservedInstancePoolEqApi(t,
						"yandex_compute_reserved_instance_pool.pool",
						"data.yandex_compute_reserved_instance_pool.pool_data",
					),
					test.AccCheckCreatedAtAttr(dataPath),
				),
			},
		},
	})
}

func testAccDataReservedInstancePoolEqApi(t *testing.T, resourcePath string, dataSourcePath string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourcePath]
		if !ok {
			return fmt.Errorf("Not found: %s", resourcePath)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)

		found, err := computesdk.NewReservedInstancePoolClient(config.SDKv2).Get(context.Background(), &compute.GetReservedInstancePoolRequest{
			ReservedInstancePoolId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("ReservedInstancePool %s not found", rs.Primary.ID)
		}

		ds, ok := s.RootModule().Resources[dataSourcePath]
		if !ok {
			return fmt.Errorf("Not found: %s", dataSourcePath)
		}

		if ds.Primary.ID != rs.Primary.ID {
			return fmt.Errorf("ReservedInstancePool %s not found", ds.Primary.ID)
		}

		if err := resource.TestCheckResourceAttr(dataSourcePath, "id", found.Id)(s); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "zone", found.ZoneId)(s); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "cloud_id", found.CloudId)(s); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "folder_id", found.FolderId)(s); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "name", found.Name)(s); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "description", found.Description)(s); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "platform_id", found.PlatformId)(s); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "size", strconv.FormatInt(found.Size, 10))(s); err != nil {
			return err
		}
		if err := testAccDataResourceSpecEqApi(s, dataSourcePath, found); err != nil {
			return err
		}
		if err := resource.TestCheckResourceAttr(dataSourcePath, "network_settings.type", found.NetworkSettings.Type.String())(s); err != nil {
			return err
		}
		if err := testAccDataPlacementPolicyEqApi(s, dataSourcePath, found); err != nil {
			return err
		}

		return nil
	}
}

func testAccDataResourceSpecEqApi(s *terraform.State, dataSourcePath string, found *compute.ReservedInstancePool) error {
	if err := resource.TestCheckResourceAttr(dataSourcePath, "resources_spec.memory", strconv.FormatInt(found.ResourcesSpec.Memory, 10))(s); err != nil {
		return err
	}
	if err := resource.TestCheckResourceAttr(dataSourcePath, "resources_spec.cores", strconv.FormatInt(found.ResourcesSpec.Cores, 10))(s); err != nil {
		return err
	}
	if err := resource.TestCheckResourceAttr(dataSourcePath, "resources_spec.gpus", strconv.FormatInt(found.ResourcesSpec.Gpus, 10))(s); err != nil {
		return err
	}
	if err := resource.TestCheckResourceAttr(dataSourcePath, "resources_spec.core_fraction", strconv.FormatInt(found.ResourcesSpec.CoreFraction, 10))(s); err != nil {
		return err
	}

	return nil
}

func testAccDataPlacementPolicyEqApi(s *terraform.State, dataSourcePath string, found *compute.ReservedInstancePool) error {
	if found.PlacementPolicy == nil {
		if err := resource.TestCheckNoResourceAttr(dataSourcePath, "placement_policy")(s); err != nil {
			return err
		}

		return nil
	}

	if err := resource.TestCheckResourceAttr(dataSourcePath, "placement_policy.placement_group_id", found.PlacementPolicy.PlacementGroupId)(s); err != nil {
		return err
	}
	if err := resource.TestCheckResourceAttr(dataSourcePath, "placement_policy.placement_group_partition", strconv.FormatInt(found.PlacementPolicy.PlacementGroupPartition, 10))(s); err != nil {
		return err
	}
	// no need to check host affinity rules - pool not support it

	return nil
}

func testAccDataSourceReservedInstancePool(poolName string) string {
	cfg, _ := testAccReservedInstancePool_basic(poolName)
	data := `
data "yandex_compute_reserved_instance_pool" "pool_data" {
  reserved_instance_pool_id = "${yandex_compute_reserved_instance_pool.pool.id}"
}
`

	return cfg + data
}

package yandex_compute_gpu_cluster_iam_binding_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	computesdk "github.com/yandex-cloud/go-sdk/v2/services/compute/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	iam "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testhelpers"
)

const timeout = 15 * time.Minute

// TestMain - add sweepers flag to the go test command
// important for sweepers run.

func TestAccComputeGpuCluster_basicIamMember(t *testing.T) {
	var (
		gpuClusterName = test.GenerateNameForResource(10)
		gpuCluster     compute.GpuCluster
		userID         = "allUsers"
		role           = "editor"
		ctx, cancel    = context.WithTimeout(context.Background(), timeout)
	)
	defer cancel()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckComputeGpuClusterDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccComputeGpuCluster_basic(gpuClusterName, role, userID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckComputeGpuClusterExists(t, "yandex_compute_gpu_cluster.foobar", &gpuCluster),
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg := test.ProviderConfig(t)
						return computesdk.NewGpuClusterClient(cfg.SDKv2), nil
					}, &gpuCluster, role, []string{"system:" + userID}),
				),
			},
		},
	})
}

func testAccCheckComputeGpuClusterDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_compute_gpu_cluster" {
			continue
		}

		_, err := computesdk.NewGpuClusterClient(config.SDKv2).Get(context.Background(), &compute.GetGpuClusterRequest{
			GpuClusterId: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("GPU cluster still exists")
		}
	}

	return nil
}

func testAccCheckComputeGpuClusterExists(t *testing.T, n string, gpuCluster *compute.GpuCluster) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)

		found, err := computesdk.NewGpuClusterClient(config.SDKv2).Get(context.Background(), &compute.GetGpuClusterRequest{
			GpuClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("GPU cluster not found")
		}

		*gpuCluster = *found

		return nil
	}
}

//revive:disable:var-naming
func testAccComputeGpuCluster_basic(name, role, userID string) string {
	return fmt.Sprintf(`
resource "yandex_compute_gpu_cluster" "foobar" {
  name              = "%s"
  interconnect_type = "INFINIBAND"

  labels = {
    my-label = "my-label-value"
  }
}

resource "yandex_compute_gpu_cluster_iam_binding" "test-gpu-binding" {
    role = "%s"
    members = ["system:%s"]
    gpu_cluster_id = yandex_compute_gpu_cluster.foobar.id
}
`, name, role, userID)
}

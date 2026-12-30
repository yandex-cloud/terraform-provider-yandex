package yandex_compute_reserved_instance_pool_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	computesdk "github.com/yandex-cloud/go-sdk/v2/services/compute/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers/iam"
)

func TestAccComputeReservedInstancePool_IAM(t *testing.T) {
	const role = "viewer"
	const poolResource = "yandex_compute_reserved_instance_pool.pool"

	for _, c := range []struct {
		kind        string
		iamResource string
		member      string
	}{
		{
			kind:        "binding",
			iamResource: "yandex_compute_reserved_instance_pool_iam_binding.test",
			member:      `members = ["serviceAccount:${yandex_iam_service_account.test-rip-service-account.id}"]`,
		},
		{
			kind:        "member",
			iamResource: "yandex_compute_reserved_instance_pool_iam_member.test",
			member:      `member = "serviceAccount:${yandex_iam_service_account.test-rip-service-account.id}"`,
		},
	} {
		t.Run(c.kind, func(t *testing.T) {
			name := acctest.RandomWithPrefix("tf-pool-iam")
			iamResource := fmt.Sprintf("yandex_compute_reserved_instance_pool_iam_%s.test_iam_rip_%s", c.kind, c.kind)
			baseConfig := testAccReservedInstancePoolIAMConfig(name)
			config := baseConfig + testAccReservedInstancePoolIAMAccessBindingConfig(c.kind, role, c.member)

			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { test.AccPreCheck(t) },
				ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
				CheckDestroy:             func(s *terraform.State) error { return testAccCheckReservedInstancePoolDestroy(t, s) },
				Steps: []resource.TestStep{
					{
						Config: config,
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr(poolResource, "size", "0"),
							resource.TestCheckResourceAttrSet(iamResource, "id"),
							resource.TestCheckResourceAttrPair(iamResource, "reserved_instance_pool_id", poolResource, "id"),
							resource.TestCheckResourceAttr(iamResource, "role", role),
							testAccCheckReservedInstancePoolIAMAccessBindings(t, poolResource, role, true),
						),
					},
					{
						Config: baseConfig,
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr(poolResource, "size", "0"),
							testAccCheckReservedInstancePoolIAMAccessBindings(t, poolResource, role, false),
						),
					},
				},
			})
		})
	}
}

func testAccCheckReservedInstancePoolIAMAccessBindings(t *testing.T, n string, role string, assigned bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()

		rs, ok := s.RootModule().Resources[n]
		if !ok || rs.Primary.ID == "" {
			return fmt.Errorf("reserved instance pool is missing from state: pool=%s", n)
		}

		config := test.ProviderConfig(t)

		client := computesdk.NewReservedInstancePoolClient(config.SDKv2)
		pool, err := client.Get(ctx, &compute.GetReservedInstancePoolRequest{ReservedInstancePoolId: rs.Primary.ID})
		if err != nil {
			return err
		}

		if pool.Size != 0 {
			return fmt.Errorf("expected reserved instance pool size 0, got %d", pool.Size)
		}

		factory := func() (iam.BindingsGetter, error) { return client, nil }
		if !assigned {
			return iam.TestAccCheckIamBindingEmpty(ctx, factory, pool, role)(s)
		}

		sa, ok := s.RootModule().Resources["yandex_iam_service_account.test-rip-service-account"]
		if !ok || sa.Primary.ID == "" {
			return fmt.Errorf("service account is missing from state: service_account=yandex_iam_service_account.test-rip-service-account")
		}

		expectedMembers := []string{"serviceAccount:" + sa.Primary.ID}
		return iam.TestAccCheckIamBindingEqualsMembers(ctx, factory, pool, role, expectedMembers)(s)
	}
}

func testAccReservedInstancePoolIAMAccessBindingConfig(
	kind string,
	role string,
	member string,
) string {
	return fmt.Sprintf(`
resource "yandex_compute_reserved_instance_pool_iam_%s" "test_iam_rip_%s" {
  reserved_instance_pool_id = yandex_compute_reserved_instance_pool.pool.id
  role = %q
  %s
}
`, kind, kind, role, member)
}

func testAccReservedInstancePoolIAMConfig(name string) string {
	return fmt.Sprintf(`
data "yandex_compute_image" "ubuntu" {
  family = "ubuntu-1804-lts"
}

resource "yandex_compute_reserved_instance_pool" "pool" {
  name        = %q
  zone        = "ru-central1-a"
  platform_id = "standard-v2"
  size        = 0

  resources_spec = {
    cores         = 2
    core_fraction = 100
    memory        = 2147483648
  }
  boot_disk_spec = {
    image_id = data.yandex_compute_image.ubuntu.id
  }
  network_settings = {
    type = "STANDARD"
  }
}

resource "yandex_iam_service_account" "test-rip-service-account" {
  name = %q
}
`, name, name)
}

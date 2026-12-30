package yandex_compute_filesystem_iam_binding_test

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

var fsName = test.GenerateNameForResource(10)

// TestMain - add sweepers flag to the go test command
// important for sweepers run.

func TestAccComputeFilesystem_basicIamMember(t *testing.T) {
	var (
		fs     compute.Filesystem
		userID = "allUsers"
		role   = "editor"

		ctx, cancel = context.WithTimeout(context.Background(), timeout)
	)

	defer cancel()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckComputeFilesystemDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccComputeFilesystemWithIAMMember_basic(fsName, role, userID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckComputeFilesystemExists(t, "yandex_compute_filesystem.foobar", &fs),
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg := test.ProviderConfig(t)
						return computesdk.NewFilesystemClient(cfg.SDKv2), nil
					}, &fs, role, []string{"system:" + userID}),
				),
			},
		},
	})
}

func testAccCheckComputeFilesystemExists(t *testing.T, n string, fs *compute.Filesystem) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)

		found, err := computesdk.NewFilesystemClient(config.SDKv2).Get(context.Background(), &compute.GetFilesystemRequest{
			FilesystemId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("Filesystem not found")
		}

		*fs = *found

		return nil
	}
}

//revive:disable:var-naming
func testAccComputeFilesystemWithIAMMember_basic(name, role, userID string) string {
	return fmt.Sprintf(`
resource "yandex_compute_filesystem" "foobar" {
  name     = "%s"
  size     = 10
  type     = "network-hdd"

  labels = {
    my-label = "my-label-value"
  }
}

resource "yandex_compute_filesystem_iam_binding" "test-filesystem-binding" {
  role = "%s"
  members = ["system:%s"]
  filesystem_id = yandex_compute_filesystem.foobar.id
}
`, name, role, userID)
}

func testAccCheckComputeFilesystemDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_compute_filesystem" {
			continue
		}

		_, err := computesdk.NewFilesystemClient(config.SDKv2).Get(context.Background(), &compute.GetFilesystemRequest{
			FilesystemId: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("filesystem still exists")
		}
	}

	return nil
}

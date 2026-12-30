package yandex_compute_snapshot_schedule_iam_binding_test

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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	snapshotScheduleResource = "yandex_compute_snapshot_schedule.foobar"
	timeout                  = time.Minute * 15
)

// TestMain - add sweepers flag to the go test command
// important for sweepers run.

//revive:disable:var-naming
func TestAccComputeSnapshotSchedule_basicIamMember(t *testing.T) {

	var (
		schedule            compute.SnapshotSchedule
		snapshotDescription = test.GenerateNameForResource(10)
		scheduleName        = test.GenerateNameForResource(10)
		diskName            = "disk1"
		userID              = "allUsers"
		role                = "editor"
		ctx, cancel         = context.WithTimeout(context.Background(), timeout)
	)
	defer cancel()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckComputeSnapshotScheduleDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccComputeSnapshotSchedule_basic(diskName, scheduleName, snapshotDescription, "my-value-for-tag", role, userID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckComputeSnapshotScheduleExists(t, snapshotScheduleResource, &schedule),
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg := test.ProviderConfig(t)
						return computesdk.NewSnapshotScheduleClient(cfg.SDKv2), nil
					}, &schedule, role, []string{"system:" + userID}),
				),
			},
		},
	})
}

func testAccCheckComputeSnapshotScheduleDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_compute_snapshot_schedule" {
			continue
		}

		_, err := computesdk.NewSnapshotScheduleClient(config.SDKv2).Get(context.Background(), &compute.GetSnapshotScheduleRequest{
			SnapshotScheduleId: rs.Primary.ID,
		})
		if err != nil {
			if grpcStatus, ok := status.FromError(err); ok && grpcStatus != nil && grpcStatus.Code() == codes.NotFound {
				return nil
			} else if ok {
				return fmt.Errorf("Error while requesting Yandex Cloud: grpc code error : %d, http message error: %s", grpcStatus.Code(), grpcStatus.Message())
			}
		}
		return fmt.Errorf("SnapshotSchedule still exists")
	}

	return nil
}

func testAccCheckComputeSnapshotScheduleExists(t *testing.T, n string, schedule *compute.SnapshotSchedule) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)

		found, err := computesdk.NewSnapshotScheduleClient(config.SDKv2).Get(context.Background(), &compute.GetSnapshotScheduleRequest{
			SnapshotScheduleId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("Snapshot schedule %s not found", n)
		}

		//goland:noinspection GoVetCopyLock (this comment suppress warning in Idea IDE about coping sync.Mutex)
		*schedule = *found

		return nil
	}
}

func testAccComputeSnapshotSchedule_basic(diskName, scheduleName, snapshotDescription, labelValue, role, userID string) string {
	return fmt.Sprintf(`
data "yandex_compute_image" "ubuntu" {
  family = "ubuntu-1804-lts"
}

resource "yandex_compute_disk" "disk1" {
  image_id = "${data.yandex_compute_image.ubuntu.id}"
  size     = 4
}

resource "yandex_compute_disk" "disk2" {
	image_id = "${data.yandex_compute_image.ubuntu.id}"
	size     = 4
  }

resource "yandex_compute_snapshot_schedule" "foobar" {
  name           = "%s"

  schedule_policy {
	expression = "0 0 1 1 *"
  }

  snapshot_count = 1

  snapshot_spec {
	description = "%s"
	labels = {
	  test_label = "test_value"
	}
  }

  labels = {
    test_label = "%s"
  }

  disk_ids = ["${yandex_compute_disk.%s.id}"]
}

resource "yandex_compute_snapshot_schedule_iam_binding" "test-binding" {
  role = "%s"
  members = ["system:%s"]
  snapshot_schedule_id = yandex_compute_snapshot_schedule.foobar.id
}

`, scheduleName, snapshotDescription, labelValue, diskName, role, userID)
}

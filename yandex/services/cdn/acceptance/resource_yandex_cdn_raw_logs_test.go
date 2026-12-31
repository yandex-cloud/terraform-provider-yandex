package acceptance

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/cdn/v1"
	cdnsdk "github.com/yandex-cloud/go-sdk/v2/services/cdn/v1"
	"google.golang.org/grpc/codes"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
)

func TestAccCDNRawLogs_basic(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	groupName := fmt.Sprintf("tf-test-cdn-raw-logs-%s", acctest.RandString(10))
	resourceCName := fmt.Sprintf("cdn-tf-raw-logs-%s.yandex.net", acctest.RandString(4))
	bucketName := fmt.Sprintf("tf-test-cdn-raw-logs-%s", acctest.RandString(10))

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckCDNRawLogsDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccCDNRawLogsConfig(groupName, resourceCName, bucketName, "logs"),
				Check: resource.ComposeTestCheckFunc(
					suite.testCDNRawLogsExists("yandex_cdn_raw_logs.foobar_raw_logs"),
					resource.TestCheckResourceAttrPair(
						"yandex_cdn_raw_logs.foobar_raw_logs", "resource_id",
						"yandex_cdn_resource.foobar_resource", "id",
					),
					resource.TestCheckResourceAttr("yandex_cdn_raw_logs.foobar_raw_logs", "bucket_name", bucketName),
					resource.TestCheckResourceAttr("yandex_cdn_raw_logs.foobar_raw_logs", "file_prefix", "logs"),
					resource.TestCheckResourceAttrSet("yandex_cdn_raw_logs.foobar_raw_logs", "status"),
				),
			},
			{
				Config: testAccCDNRawLogsConfig(groupName, resourceCName, bucketName, "cdn-logs"),
				Check: resource.ComposeTestCheckFunc(
					suite.testCDNRawLogsExists("yandex_cdn_raw_logs.foobar_raw_logs"),
					resource.TestCheckResourceAttr("yandex_cdn_raw_logs.foobar_raw_logs", "bucket_name", bucketName),
					resource.TestCheckResourceAttr("yandex_cdn_raw_logs.foobar_raw_logs", "file_prefix", "cdn-logs"),
					resource.TestCheckResourceAttrSet("yandex_cdn_raw_logs.foobar_raw_logs", "status"),
				),
			},
			{
				Config: testAccCDNRawLogsConfig(groupName, resourceCName, bucketName, ""),
				Check: resource.ComposeTestCheckFunc(
					suite.testCDNRawLogsExists("yandex_cdn_raw_logs.foobar_raw_logs"),
					resource.TestCheckResourceAttr("yandex_cdn_raw_logs.foobar_raw_logs", "bucket_name", bucketName),
					resource.TestCheckResourceAttr("yandex_cdn_raw_logs.foobar_raw_logs", "file_prefix", ""),
					resource.TestCheckResourceAttrSet("yandex_cdn_raw_logs.foobar_raw_logs", "status"),
				),
			},
			{
				ResourceName:            "yandex_cdn_raw_logs.foobar_raw_logs",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"status"},
			},
		},
	})
}

func (suite testSuite) testAccCheckCDNRawLogsDestroy(s *terraform.State) error {
	config, configErr := suite.Config()
	if configErr != nil {
		return configErr
	}

	client := cdnsdk.NewRawLogsClient(config.SDK)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_cdn_raw_logs" {
			continue
		}

		resp, err := client.Get(context.Background(), &cdn.GetRawLogsRequest{
			ResourceId: rs.Primary.ID,
		})
		if sdkcommon.IsStatusWithCode(err, codes.NotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if resp.GetStatus() != cdn.RawLogsStatus_RAW_LOGS_STATUS_NOT_ACTIVATED {
			return fmt.Errorf("CDN Raw Logs for resource %q are still active (status: %s)", rs.Primary.ID, resp.GetStatus().String())
		}
	}

	return nil
}

func (suite testSuite) testCDNRawLogsExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		config, configErr := suite.Config()
		if configErr != nil {
			return configErr
		}

		client := cdnsdk.NewRawLogsClient(config.SDK)
		resp, err := client.Get(context.Background(), &cdn.GetRawLogsRequest{
			ResourceId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}
		if resp.GetStatus() == cdn.RawLogsStatus_RAW_LOGS_STATUS_NOT_ACTIVATED {
			return fmt.Errorf("CDN Raw Logs for resource %q are not activated", rs.Primary.ID)
		}

		return nil
	}
}

func testAccCDNRawLogsConfig(groupName, resourceCNAME, bucketName, filePrefix string) string {
	return fmt.Sprintf(`
resource "yandex_storage_bucket" "logs" {
  bucket        = "%s"
  force_destroy = true
}

resource "yandex_cdn_origin_group" "foo_cdn_group" {
  name = "%s"

  origin {
    source = "ya.ru"
  }
}

resource "yandex_cdn_resource" "foobar_resource" {
  cname           = "%s"
  origin_group_id = yandex_cdn_origin_group.foo_cdn_group.id
}

resource "yandex_cdn_raw_logs" "foobar_raw_logs" {
  resource_id = yandex_cdn_resource.foobar_resource.id
  bucket_name = yandex_storage_bucket.logs.bucket
  file_prefix = "%s"
}
`, bucketName, groupName, resourceCNAME, filePrefix)
}

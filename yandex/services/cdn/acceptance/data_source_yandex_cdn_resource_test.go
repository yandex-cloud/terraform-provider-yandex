package acceptance

import (
	"fmt"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/acceptanceenv"

	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDataSourceCDNResource_byID(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	groupName := fmt.Sprintf("tf-test-ds-cdn-resource-%s", acctest.RandString(4))
	cname := fmt.Sprintf(
		"cdn.%s-yandex-test.net", acctest.RandomWithPrefix("tf-test-by-id"),
	)
	folderID := acceptanceenv.FolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckCDNResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceCustomCDNResourceConfig(groupName, cname, "", true),
				Check:  testAccCheckCDNResource(folderID, cname),
			},
		},
	})
}

func TestAccDataSourceCDNResource_byName(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	groupName := fmt.Sprintf("tf-test-ds-cdn-resource-%s", acctest.RandString(4))
	cname := fmt.Sprintf(
		"cdn.%s-yandex-test.net", acctest.RandomWithPrefix("tf-test-by-name"),
	)
	folderID := acceptanceenv.FolderID()

	sslCert := `
ssl_certificate {
	type = "not_used"
}
`
	testCheckFunc := resource.ComposeTestCheckFunc(
		testAccCheckCDNResource(folderID, cname),
		resource.TestCheckResourceAttr("data.yandex_cdn_resource.cdn_resource_ds", "ssl_certificate.0.type", "not_used"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckCDNResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceCustomCDNResourceConfig(groupName, cname, sslCert, false),
				Check:  testCheckFunc,
			},
		},
	})
}

func testAccCheckCDNResource(folderID, cname string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		statecheck.CheckResourceIDField("data.yandex_cdn_resource.cdn_resource_ds", "resource_id"),
		resource.TestCheckResourceAttr("data.yandex_cdn_resource.cdn_resource_ds", "cname", cname),
		resource.TestCheckResourceAttrSet("data.yandex_cdn_resource.cdn_resource_ds", "id"),
		resource.TestCheckResourceAttrSet("data.yandex_cdn_resource.cdn_resource_ds", "resource_id"),
		resource.TestCheckResourceAttr("data.yandex_cdn_resource.cdn_resource_ds", "folder_id", folderID),
		resource.TestCheckResourceAttr("data.yandex_cdn_resource.cdn_resource_ds", "active", "false"),
		resource.TestCheckResourceAttr("data.yandex_cdn_resource.cdn_resource_ds", "secondary_hostnames.#", "0"),
		statecheck.CheckCreatedAtAttr("data.yandex_cdn_resource.cdn_resource_ds"),
	)
}

// TODO: resource options.
func testAccDataSourceCustomCDNResourceResourceConfig(groupName, cname, sslCert string) string {
	return fmt.Sprintf(`
resource "yandex_cdn_origin_group" "cdn_group" {
	name     = "%s"

	origin {
		source = "ya.ru"
	}
}

resource "yandex_cdn_resource" "foo" {
	cname = "%s"

	active = false

	origin_protocol = "https"

	origin_group_name = yandex_cdn_origin_group.cdn_group.name

	%s
}

`, groupName, cname, sslCert)
}

func testAccDataSourceCustomCDNResourceConfig(groupName, cname, sslCert string, useID bool) string {
	if useID {
		return testAccDataSourceCustomCDNResourceResourceConfig(groupName, cname, sslCert) + cdnResourceDataByIDConfig
	}

	return testAccDataSourceCustomCDNResourceResourceConfig(groupName, cname, sslCert) + cdnResourceDataByNameConfig
}

const cdnResourceDataByIDConfig = `
data "yandex_cdn_resource" "cdn_resource_ds" {
  resource_id = "${yandex_cdn_resource.foo.id}"
}
`

const cdnResourceDataByNameConfig = `
data "yandex_cdn_resource" "cdn_resource_ds" {
  cname = "${yandex_cdn_resource.foo.cname}"
}
`

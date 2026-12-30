package acceptance

import (
	"context"
	"fmt"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	computefixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/compute/testfixtures"

	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
	computesdk "github.com/yandex-cloud/go-sdk/v2/services/compute/v1"
)

//revive:disable:var-naming
func TestAccComputeImage_basic(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var image compute.Image

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		CheckDestroy: func(s *terraform.State) error {
			providerConfig, configErr := acceptance.PluginSDKConfig(t)
			if configErr != nil {
				return configErr
			}
			return computefixtures.CheckImageDestroy(providerConfig, s)
		},
		Steps: []resource.TestStep{
			{
				Config: testAccComputeImage_basic("image-test-" + acctest.RandString(8)),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckComputeImageExists(
						"yandex_compute_image.foobar", &image),
					testAccCheckComputeImageDescription(&image, "description-test"),
					testAccCheckComputeImageFamily(&image, "ubuntu-1804-lts"),
					testAccCheckComputeImageContainsLabel(&image, "tf-label", "tf-label-value"),
					testAccCheckComputeImageContainsLabel(&image, "empty-label", ""),
					statecheck.CheckCreatedAtAttr("yandex_compute_image.foobar"),
				),
			},
		},
	})
}

func TestAccComputeImage_productID(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	t.Skip("broken test")
	var image compute.Image

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		CheckDestroy: func(s *terraform.State) error {
			providerConfig, configErr := acceptance.PluginSDKConfig(t)
			if configErr != nil {
				return configErr
			}
			return computefixtures.CheckImageDestroy(providerConfig, s)
		},
		Steps: []resource.TestStep{
			{
				Config: testAccComputeImage_productID("image-test-" + acctest.RandString(8)),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckComputeImageExists(
						"yandex_compute_image.foobar", &image),
					testAccCheckComputeImageDescription(&image, "description-test"),
					testAccCheckComputeImageFamily(&image, "kube-master"),
					testAccCheckComputeImageContainsLabel(&image, "tf-label", "tf-label-value"),
					testAccCheckComputeImageContainsLabel(&image, "empty-label", ""),
					testAccCheckComputeImageContainsProductId(&image, "super-product"),
					testAccCheckComputeImageContainsProductId(&image, "very-good"),
					statecheck.CheckCreatedAtAttr("yandex_compute_image.foobar"),
				),
			},
		},
	})
}

func TestAccComputeImage_update(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var image compute.Image

	name := "image-test-" + acctest.RandString(8)
	// Only labels supports an update
	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		CheckDestroy: func(s *terraform.State) error {
			providerConfig, configErr := acceptance.PluginSDKConfig(t)
			if configErr != nil {
				return configErr
			}
			return computefixtures.CheckImageDestroy(providerConfig, s)
		},
		Steps: []resource.TestStep{
			{
				Config: testAccComputeImage_basic(name),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckComputeImageExists(
						"yandex_compute_image.foobar", &image),
					testAccCheckComputeImageContainsLabel(&image, "tf-label", "tf-label-value"),
					testAccCheckComputeImageContainsLabel(&image, "empty-label", ""),
					statecheck.CheckCreatedAtAttr("yandex_compute_image.foobar"),
				),
			},
			{
				Config: testAccComputeImage_update(name),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckComputeImageExists(
						"yandex_compute_image.foobar", &image),
					testAccCheckComputeImageDoesNotContainLabel(&image, "tf-label"),
					testAccCheckComputeImageContainsLabel(&image, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckComputeImageContainsLabel(&image, "new-field", "only-shows-up-when-updated"),
					statecheck.CheckCreatedAtAttr("yandex_compute_image.foobar"),
				),
			},
			{
				ResourceName:            "yandex_compute_image.foobar",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"source_url", "source_family"},
			},
		},
	})
}

func TestAccComputeImage_basedondisk(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var image compute.Image

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		CheckDestroy: func(s *terraform.State) error {
			providerConfig, configErr := acceptance.PluginSDKConfig(t)
			if configErr != nil {
				return configErr
			}
			return computefixtures.CheckImageDestroy(providerConfig, s)
		},
		Steps: []resource.TestStep{
			{
				Config: testAccComputeImage_basedondisk(),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckComputeImageExists(
						"yandex_compute_image.foobar", &image),
					testAccCheckComputeImageHasSourceDisk("yandex_compute_image.foobar"),
					statecheck.CheckCreatedAtAttr("yandex_compute_image.foobar"),
					resource.TestCheckResourceAttr("yandex_compute_image.foobar", "hardware_generation.#", "1"),
					resource.TestCheckResourceAttr("yandex_compute_image.foobar", "hardware_generation.0.legacy_features.#", "1"),
				),
			},
			{
				ResourceName:            "yandex_compute_image.foobar",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"source_snapshot", "source_disk", "source_url", "source_image"},
			},
		},
	})
}

func TestAccComputeImage_osType(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var imageLinux, imageWindows compute.Image

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		CheckDestroy: func(s *terraform.State) error {
			providerConfig, configErr := acceptance.PluginSDKConfig(t)
			if configErr != nil {
				return configErr
			}
			return computefixtures.CheckImageDestroy(providerConfig, s)
		},
		Steps: []resource.TestStep{
			{
				Config: testAccComputeImage_osTypeLinux("image-linux-" + acctest.RandString(8)),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckComputeImageExists("yandex_compute_image.linux", &imageLinux),
					testAccCheckComputeImageOsType(&imageLinux, compute.Os_LINUX),
					resource.TestCheckResourceAttr("yandex_compute_image.linux", "os_type", "LINUX"),
				),
			},
			{
				Config: testAccComputeImage_osTypeWindows("image-windows-" + acctest.RandString(8)),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckComputeImageExists("yandex_compute_image.windows", &imageWindows),
					testAccCheckComputeImageOsType(&imageWindows, compute.Os_WINDOWS),
					resource.TestCheckResourceAttr("yandex_compute_image.windows", "os_type", "WINDOWS"),
				),
			},
		},
	})
}

func (suite testSuite) testAccCheckComputeImageExists(n string, image *compute.Image) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		found, err := computesdk.NewImageClient(config.SDK).Get(context.Background(), &compute.GetImageRequest{
			ImageId: rs.Primary.ID,
		})

		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("Image not found")
		}

		*image = *found

		return nil
	}
}

func testAccCheckComputeImageDescription(image *compute.Image, description string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if image.Description != description {
			return fmt.Errorf("Wrong image description: expected '%s' got '%s'", description, image.Description)
		}
		return nil
	}
}

func testAccCheckComputeImageFamily(image *compute.Image, family string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if image.Family != family {
			return fmt.Errorf("Wrong image family: expected '%s' got '%s'", family, image.Family)
		}
		return nil
	}
}

func testAccCheckComputeImageContainsLabel(image *compute.Image, key string, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		v, ok := image.Labels[key]
		if !ok {
			return fmt.Errorf("Expected label with key '%s' not found", key)
		}
		if v != value {
			return fmt.Errorf("Incorrect label value for key '%s': expected '%s' but found '%s'", key, value, v)
		}
		return nil
	}
}

func testAccCheckComputeImageContainsProductId(image *compute.Image, expectedProductID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {

		for _, productID := range image.ProductIds {
			if productID == expectedProductID {
				return nil
			}
		}

		return fmt.Errorf("Expected product_id '%s' was not found", expectedProductID)
	}
}

func testAccCheckComputeImageDoesNotContainLabel(image *compute.Image, key string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if v, ok := image.Labels[key]; ok {
			return fmt.Errorf("Expected no label for key '%s' but found one with value '%s'", key, v)
		}

		return nil
	}
}

func testAccCheckComputeImageHasSourceDisk(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		rs_attr := rs.Primary.Attributes
		image_source_attrs_to_test := []string{"source_snapshot", "source_disk", "source_url", "source_image"}

		for _, attr_to_check := range image_source_attrs_to_test {
			if _, ok := rs_attr[attr_to_check]; ok {
				return nil
			}
		}

		return fmt.Errorf("No one source attribure found for image %s", n)
	}
}

func testAccCheckComputeImageOsType(image *compute.Image, expectedOsType compute.Os_Type) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if image.Os.Type != expectedOsType {
			return fmt.Errorf("Wrong OS type: expected '%s' got '%s'", expectedOsType.String(), image.Os.Type.String())
		}
		return nil
	}
}

func testAccComputeImage_basic(name string) string {
	return fmt.Sprintf(`
resource "yandex_compute_image" "foobar" {
  name          = "%s"
  description   = "description-test"
  family        = "ubuntu-1804-lts"
  source_family = "ubuntu-1804-lts"
  min_disk_size = 10
  os_type       = "LINUX"

  labels = {
    tf-label    = "tf-label-value"
    empty-label = ""
  }
}
`, name)
}

func testAccComputeImage_productID(name string) string {
	return fmt.Sprintf(`
resource "yandex_compute_image" "foobar" {
  name          = "%s"
  description   = "description-test"
  family        = "kube-master"
  source_url    = "https://storage.yandexcloud.net/image4tests/kube-master-bios.img"
  min_disk_size = 10
  os_type       = "LINUX"

  labels = {
    tf-label    = "tf-label-value"
    empty-label = ""
  }

  product_ids = [
    "super-product",
    "very-good",
  ]
}
`, name)
}

func testAccComputeImage_update(name string) string {
	return fmt.Sprintf(`
resource "yandex_compute_image" "foobar" {
  name          = "%s"
  description   = "description-test"
  source_family = "ubuntu-1804-lts"
  min_disk_size = 10
  os_type       = "LINUX"

  labels = {
    empty-label = "oh-look-theres-a-label-now"
    new-field   = "only-shows-up-when-updated"
  }
}
`, name)
}

func testAccComputeImage_basedondisk() string {
	return fmt.Sprintf(`
data "yandex_compute_image" "ubuntu" {
  family = "ubuntu-1804-lts"
}

resource "yandex_compute_disk" "foobar" {
  name     = "disk-test-%s"
  zone     = "ru-central1-a"
  image_id = "${data.yandex_compute_image.ubuntu.id}"
  size     = 4
  hardware_generation {
    legacy_features {
	  pci_topology = "PCI_TOPOLOGY_V2"
	}
  }
}

resource "yandex_compute_image" "foobar" {
  name          = "image-test-%s"
  source_disk   = "${yandex_compute_disk.foobar.id}"
  min_disk_size = 8
  os_type       = "LINUX"
  hardware_generation {
    legacy_features {
      pci_topology = "PCI_TOPOLOGY_V2"
    }
  }
}
`, acctest.RandString(8), acctest.RandString(8))
}

func testAccComputeImage_osTypeLinux(name string) string {
	return fmt.Sprintf(`
resource "yandex_compute_image" "linux" {
  name          = "%s"
  source_family = "ubuntu-1804-lts"
  min_disk_size = 10
  os_type       = "LINUX"
}
`, name)
}

func testAccComputeImage_osTypeWindows(name string) string {
	return fmt.Sprintf(`
resource "yandex_compute_image" "windows" {
  name          = "%s"
  source_family = "fotonsrv-kosmosvm2025"
  min_disk_size = 60
  os_type       = "WINDOWS"
}
`, name)
}

package yandex_container_registry_test

import (
	"context"
	"fmt"
	"github.com/yandex-cloud/go-sdk/v2"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/containerregistry/v1"
	containerregistrysdk "github.com/yandex-cloud/go-sdk/v2/services/containerregistry/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

//revive:disable:var-naming
func TestAccContainerRegistry_UpgradeFromSDKv2(t *testing.T) {
	t.Parallel()

	registryName := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	var registry containerregistry.Registry
	folderID := test.GetExampleFolderID()

	publishedSDK := test.PublishedProviderSDK(t)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { test.AccPreCheck(t) },
		CheckDestroy: func(s *terraform.State) error { return testAccCheckContainerRegistryDestroy(publishedSDK, s) },
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"yandex": {
						VersionConstraint: "0.150.0",
						Source:            "yandex-cloud/yandex",
					},
				},
				Config: testAccContainerRegistry_basic(registryName, folderID, "my-value-for-tag"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckContainerRegistryExists(publishedSDK, "yandex_container_registry.foobar", &registry),
					test.AccCheckCreatedAtAttr("yandex_container_registry.foobar"),
					testAccCheckContainerRegistryName(&registry, registryName),
					testAccCheckContainerRegistryContainsLabel(&registry, "test_label", "my-value-for-tag"),
					testAccCheckContainerRegistryStatus(&registry, "active"),
				),
			},
			{
				ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
				Config:                   testAccContainerRegistry_basic(registryName, folderID, "my-value-for-tag"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

//revive:disable:var-naming
func TestAccContainerRegistry_basic(t *testing.T) {
	t.Parallel()

	registryName := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	var registry containerregistry.Registry
	folderID := test.GetExampleFolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckContainerRegistryDestroy(test.ProviderSDK(t), s) },
		Steps: []resource.TestStep{
			{
				Config: testAccContainerRegistry_basic(registryName, folderID, "my-value-for-tag"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
					test.AccCheckCreatedAtAttr("yandex_container_registry.foobar"),
					testAccCheckContainerRegistryName(&registry, registryName),
					testAccCheckContainerRegistryContainsLabel(&registry, "test_label", "my-value-for-tag"),
					testAccCheckContainerRegistryStatus(&registry, "active"),
				),
			},
		},
	})
}

func TestAccContainerRegistry_updateNameAndLabels(t *testing.T) {
	t.Parallel()

	var registry containerregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", acctest.RandString(10))
	folderID := test.GetExampleFolderID()
	var registryID string
	var afterUpdateRegistryID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckContainerRegistryDestroy(test.ProviderSDK(t), s) },
		Steps: []resource.TestStep{
			{
				Config: testAccContainerRegistry_basic(registryName, folderID, "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
				),
			},
			{
				Config: testAccContainerRegistry_update("new-registry-name", folderID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_container_registry.foobar", "id", &registry.Id),
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
					resource.TestCheckResourceAttr("yandex_container_registry.foobar", "name", "new-registry-name"),
					testAccCheckContainerRegistryName(&registry, "new-registry-name"),
					testAccCheckContainerRegistryContainsLabel(&registry, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckContainerRegistryContainsLabel(&registry, "new-field", "only-shows-up-when-updated"),
					resource.TestCheckResourceAttr("yandex_container_registry.foobar",
						"labels.empty-label", "oh-look-theres-a-label-now"),
					resource.TestCheckResourceAttr("yandex_container_registry.foobar",
						"labels.new-field", "only-shows-up-when-updated"),
					testAccCheckContainerRegistryDoesNotContainLabel(&registry, "test_label"),
					testAccCheckRegistyIdsEqual(&registryID, &afterUpdateRegistryID),
				),
			},
			{
				ResourceName:      "yandex_container_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContainerRegistry_updateOnlyName(t *testing.T) {
	t.Parallel()

	var registry containerregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", acctest.RandString(10))
	folderID := test.GetExampleFolderID()
	var registryID string
	var afterUpdateRegistryID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckContainerRegistryDestroy(test.ProviderSDK(t), s) },
		Steps: []resource.TestStep{
			{
				Config: testAccContainerRegistry_basic(registryName, folderID, "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
				),
			},
			{
				Config: testAccContainerRegistry_basic("new-registry-name", folderID, "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_container_registry.foobar", "id", &registry.Id),
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
					resource.TestCheckResourceAttr("yandex_container_registry.foobar", "name", "new-registry-name"),
					testAccCheckContainerRegistryName(&registry, "new-registry-name"),
					testAccCheckRegistyIdsEqual(&registryID, &afterUpdateRegistryID),
				),
			},
			{
				ResourceName:      "yandex_container_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContainerRegistry_updateOnlyLabels(t *testing.T) {
	t.Parallel()

	var registry containerregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", acctest.RandString(10))
	folderID := test.GetExampleFolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckContainerRegistryDestroy(test.ProviderSDK(t), s) },
		Steps: []resource.TestStep{
			{
				Config: testAccContainerRegistry_basic(registryName, folderID, "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
				),
			},
			{
				Config: testAccContainerRegistry_update(registryName, folderID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_container_registry.foobar", "id", &registry.Id),
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
					testAccCheckContainerRegistryContainsLabel(&registry, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckContainerRegistryContainsLabel(&registry, "new-field", "only-shows-up-when-updated"),
					testAccCheckContainerRegistryDoesNotContainLabel(&registry, "test_label"),
					resource.TestCheckResourceAttr("yandex_container_registry.foobar",
						"labels.empty-label", "oh-look-theres-a-label-now"),
					resource.TestCheckResourceAttr("yandex_container_registry.foobar",
						"labels.new-field", "only-shows-up-when-updated"),
				),
			},
			{
				ResourceName:      "yandex_container_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContainerRegistry_updateLabelValue(t *testing.T) {
	t.Parallel()

	var registry containerregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", acctest.RandString(10))
	folderID := test.GetExampleFolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckContainerRegistryDestroy(test.ProviderSDK(t), s) },
		Steps: []resource.TestStep{
			{
				Config: testAccContainerRegistry_basic(registryName, folderID, "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
				),
			},
			{
				Config: testAccContainerRegistry_basic(registryName, folderID, "my-new-value"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_container_registry.foobar", "id", &registry.Id),
					testAccCheckContainerRegistryExists(test.ProviderSDK(t), "yandex_container_registry.foobar", &registry),
					testAccCheckContainerRegistryContainsLabel(&registry, "test_label", "my-new-value"),
					resource.TestCheckResourceAttr("yandex_container_registry.foobar",
						"labels.test_label", "my-new-value"),
				),
			},
			{
				ResourceName:      "yandex_container_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckContainerRegistryDestroy(client func() *sdk.SDK, s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_container_registry" {
			continue
		}

		_, err := containerregistrysdk.NewRegistryClient(client()).Get(context.Background(), &containerregistry.GetRegistryRequest{
			RegistryId: rs.Primary.ID,
		})

		if err != nil {
			if grpcStatus, ok := status.FromError(err); ok && grpcStatus != nil && grpcStatus.Code() == codes.NotFound {
				return nil
			} else if ok {
				return fmt.Errorf("Error while requesting Yandex Cloud: grpc code error : %d, http message error: %s", grpcStatus.Code(), grpcStatus.Message())
			}
			return fmt.Errorf("Container Registry still exists")
		}
	}

	return nil
}

func testAccCheckContainerRegistryExists(getSDK func() *sdk.SDK, n string, registry *containerregistry.Registry) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		found, err := containerregistrysdk.NewRegistryClient(getSDK()).Get(context.Background(), &containerregistry.GetRegistryRequest{
			RegistryId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("Container Registry %s not found", n)
		}

		*registry = *found
		return nil
	}
}

func testAccCheckContainerRegistryName(registry *containerregistry.Registry, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if registry.Name != name {
			return fmt.Errorf("Wrong Container Registry name: expected '%s' got '%s'", name, registry.Name)
		}
		return nil
	}
}

func testAccCheckContainerRegistryStatus(registry *containerregistry.Registry, status string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		registryStatus := strings.ToLower(registry.Status.String())
		if registryStatus != status {
			return fmt.Errorf("Wrong Container Registry status: expected '%s' got '%s'", status, registryStatus)
		}
		return nil
	}
}

func testAccCheckContainerRegistryContainsLabel(registry *containerregistry.Registry, key string, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		v, ok := registry.Labels[key]
		if !ok {
			return fmt.Errorf("Expected label with key '%s' not found", key)
		}
		if v != value {
			return fmt.Errorf("Incorrect label value for key '%s': expected '%s' but found '%s'", key, value, v)
		}
		return nil
	}
}

func testAccCheckContainerRegistryDoesNotContainLabel(registry *containerregistry.Registry, key string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if v, ok := registry.Labels[key]; ok {
			return fmt.Errorf("Expected no label for key '%s' but found one with value '%s'", key, v)
		}

		return nil
	}
}

func testAccCheckRegistyIdsEqual(registryID *string, afterUpdateRegistryID *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if *registryID != *afterUpdateRegistryID {
			return fmt.Errorf("Container Registry id has changed: before '%s', after update '%s'", *registryID, *afterUpdateRegistryID)
		}

		return nil
	}
}

func testAccContainerRegistry_update(name, folderID string) string {
	return fmt.Sprintf(`
resource "yandex_container_registry" "foobar" {
  name      = "%s"
  folder_id = "%s"

  labels = {
    empty-label = "oh-look-theres-a-label-now"
    new-field   = "only-shows-up-when-updated"
  }
}
`, name, folderID)
}

func testAccContainerRegistry_basic(name, folderID, labelValue string) string {
	return fmt.Sprintf(`
resource "yandex_container_registry" "foobar" {
  name      = "%s"
  folder_id = "%s"

  labels = {
    test_label = "%s"
  }
}
`, name, folderID, labelValue)
}

package yandex_cloudregistry_registry_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	yandex_framework "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"

	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/cloudregistry/v1"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/operation"
	cloudregistrysdk "github.com/yandex-cloud/go-sdk/v2/services/cloudregistry/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMain(m *testing.M) { test.RunAcceptanceReplay(m, "TestAccCloudRegistry_basic") }

//revive:disable:var-naming
func TestAccCloudRegistry_basic(t *testing.T) {
	test.RunReplayableAcceptance(t, []string{
		cloudregistry.RegistryService_Create_FullMethodName,
		cloudregistry.RegistryService_Get_FullMethodName,
		cloudregistry.RegistryService_Delete_FullMethodName,
		operation.OperationService_Get_FullMethodName,
	}, func(randomString func(int) string) resource.TestCase {
		var registry cloudregistry.Registry
		registryName := "tf-test-" + randomString(10)
		return resource.TestCase{
			PreCheck:                 func() { test.AccPreCheck(t) },
			ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
			CheckDestroy: func(s *terraform.State) error {
				id := registry.GetId()
				if id == "" {
					return fmt.Errorf("Registry CheckDestroy requires the created ID")
				}
				return checkCloudRegistryDestroyed(t, s, id)
			},
			Steps: []resource.TestStep{
				{
					Config: testAccCloudRegistry_basic(registryName, test.GetExampleFolderID(), cloudregistry.Registry_Kind_name[3], cloudregistry.Registry_Type_name[1], "my-value-for-tag"),
					Check: resource.ComposeTestCheckFunc(
						testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
						test.AccCheckCreatedAtAttr("yandex_cloudregistry_registry.foobar"),
						testAccCheckCloudRegistryName(&registry, registryName),
						testAccCheckCloudRegistryContainsLabel(&registry, "test-label", "my-value-for-tag"),
						testAccCheckCloudRegistryStatus(&registry, "active"),
					),
				},
			},
		}
	})
}

func TestAccCloudRegistry_updateNameAndLabels(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", acctest.RandString(10))
	folderID := test.GetExampleFolderID()
	var registryID string
	var afterUpdateRegistryID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					func(s *terraform.State) error {
						registryID = registry.Id
						return nil
					},
				),
			},
			{
				Config: testAccCloudRegistry_update("new-registry-name", folderID, "DOCKER", "LOCAL"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_cloudregistry_registry.foobar", "id", &registry.Id),
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar", "name", "new-registry-name"),
					testAccCheckCloudRegistryName(&registry, "new-registry-name"),
					testAccCheckCloudRegistryContainsLabel(&registry, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckCloudRegistryContainsLabel(&registry, "new-field", "only-shows-up-when-updated"),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar",
						"labels.empty-label", "oh-look-theres-a-label-now"),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar",
						"labels.new-field", "only-shows-up-when-updated"),
					testAccCheckCloudRegistryDoesNotContainLabel(&registry, "test-label"),
					func(s *terraform.State) error {
						afterUpdateRegistryID = registry.Id
						return nil
					},
					testAccCheckCloudRegistyIdsEqual(&registryID, &afterUpdateRegistryID),
				),
			},
			{
				ResourceName:      "yandex_cloudregistry_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccCloudRegistry_updateOnlyName(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", acctest.RandString(10))
	folderID := test.GetExampleFolderID()
	var registryID string
	var afterUpdateRegistryID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					testAccCheckCloudRegistryLabel(&registry, "test-label", "my-init-value"),
					func(s *terraform.State) error {
						registryID = registry.Id
						return nil
					},
				),
			},
			{
				Config: testAccCloudRegistry_basic("new-registry-name", folderID, "DOCKER", "LOCAL", "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_cloudregistry_registry.foobar", "id", &registry.Id),
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar", "name", "new-registry-name"),
					testAccCheckCloudRegistryContainsLabel(&registry, "test-label", "my-init-value"),
					testAccCheckCloudRegistryName(&registry, "new-registry-name"),
					func(s *terraform.State) error {
						afterUpdateRegistryID = registry.Id
						return nil
					},
					testAccCheckCloudRegistyIdsEqual(&registryID, &afterUpdateRegistryID),
				),
			},
			{
				ResourceName:      "yandex_cloudregistry_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccCloudRegistry_updateOnlyLabels(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", strings.ToLower(acctest.RandString(10)))
	folderID := test.GetExampleFolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
				),
			},
			{
				Config: testAccCloudRegistry_update(registryName, folderID, "DOCKER", "LOCAL"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_cloudregistry_registry.foobar", "id", &registry.Id),
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					testAccCheckCloudRegistryContainsLabel(&registry, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckCloudRegistryContainsLabel(&registry, "new-field", "only-shows-up-when-updated"),
					testAccCheckCloudRegistryDoesNotContainLabel(&registry, "test-label"),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar",
						"labels.empty-label", "oh-look-theres-a-label-now"),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar",
						"labels.new-field", "only-shows-up-when-updated"),
				),
			},
			{
				ResourceName:      "yandex_cloudregistry_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccCloudRegistry_updateOnlyDescription(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", acctest.RandString(10))
	folderID := test.GetExampleFolderID()
	var registryID string
	var afterUpdateRegistryID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					testAccCheckCloudRegistryLabel(&registry, "test-label", "my-init-value"),
				),
			},
			{
				Config: testAccCloudRegistry_updateDescription(registryName, folderID, "DOCKER", "LOCAL", "new-description"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_cloudregistry_registry.foobar", "id", &registry.Id),
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar", "description", "new-description"),
					testAccCheckCloudRegistryDescription(&registry, "new-description"),
					testAccCheckCloudRegistyIdsEqual(&registryID, &afterUpdateRegistryID),
				),
			},
			{
				ResourceName:      "yandex_cloudregistry_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccCloudRegistry_updateLabelValue(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-update-%s", strings.ToLower(acctest.RandString(10)))
	folderID := test.GetExampleFolderID()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
				),
			},
			{
				Config: testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-new-value"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr("yandex_cloudregistry_registry.foobar", "id", &registry.Id),
					testAccCheckCloudRegistryExists(t, "yandex_cloudregistry_registry.foobar", &registry),
					testAccCheckCloudRegistryContainsLabel(&registry, "test-label", "my-new-value"),
					resource.TestCheckResourceAttr("yandex_cloudregistry_registry.foobar",
						"labels.test-label", "my-new-value"),
				),
			},
			{
				ResourceName:      "yandex_cloudregistry_registry.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

const (
	cloudRegistryDefaultPropertyKey   = "immutableArtifactsPolicy"
	cloudRegistryDefaultPropertyValue = "DISABLED"

	cloudRegistryResourceAddr = "yandex_cloudregistry_registry.foobar"
)

func TestAccCloudRegistry_createWithPropertyWithDefaultValue(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-props-create-%s", strings.ToLower(acctest.RandString(10)))
	folderID := test.GetExampleFolderID()
	config := testAccCloudRegistry_properties(registryName, folderID, "DOCKER", "LOCAL",
		cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResourceAddr, &registry),
					resource.TestCheckResourceAttr(cloudRegistryResourceAddr,
						"properties."+cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue),
					testAccCheckCloudRegistryPropertyOmittedByAPI(&registry, cloudRegistryDefaultPropertyKey),
				),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
			{
				ResourceName:            cloudRegistryResourceAddr,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"properties"},
			},
		},
	})
}

func TestAccCloudRegistry_addPropertyWithDefaultValue(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-props-add-%s", strings.ToLower(acctest.RandString(10)))
	folderID := test.GetExampleFolderID()
	withProperty := testAccCloudRegistry_properties(registryName, folderID, "DOCKER", "LOCAL",
		cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-init-value"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResourceAddr, &registry),
					resource.TestCheckNoResourceAttr(cloudRegistryResourceAddr,
						"properties."+cloudRegistryDefaultPropertyKey),
				),
			},
			{
				Config: withProperty,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr(cloudRegistryResourceAddr, "id", &registry.Id),
					testAccCheckCloudRegistryExists(t, cloudRegistryResourceAddr, &registry),
					resource.TestCheckResourceAttr(cloudRegistryResourceAddr,
						"properties."+cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue),
					testAccCheckCloudRegistryPropertyOmittedByAPI(&registry, cloudRegistryDefaultPropertyKey),
				),
			},
			{
				Config:   withProperty,
				PlanOnly: true,
			},
			{
				ResourceName:            cloudRegistryResourceAddr,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"properties"},
			},
		},
	})
}

func TestAccCloudRegistry_removePropertyWithDefaultValue(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-props-remove-%s", strings.ToLower(acctest.RandString(10)))
	folderID := test.GetExampleFolderID()
	emptyProperties := testAccCloudRegistry_propertiesEmpty(registryName, folderID, "DOCKER", "LOCAL")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistry_properties(registryName, folderID, "DOCKER", "LOCAL",
					cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResourceAddr, &registry),
					resource.TestCheckResourceAttr(cloudRegistryResourceAddr,
						"properties."+cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue),
				),
			},
			{
				Config:   testAccCloudRegistry_basic(registryName, folderID, "DOCKER", "LOCAL", "my-init-value"),
				PlanOnly: true,
			},
			{
				Config: emptyProperties,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResourceAddr, &registry),
					resource.TestCheckNoResourceAttr(cloudRegistryResourceAddr,
						"properties."+cloudRegistryDefaultPropertyKey),
				),
			},
			{
				Config:   emptyProperties,
				PlanOnly: true,
			},
		},
	})
}

func TestAccCloudRegistry_importPropertyWithDefaultValue(t *testing.T) {

	var registry cloudregistry.Registry
	registryName := fmt.Sprintf("tf-test-props-import-%s", strings.ToLower(acctest.RandString(10)))
	folderID := test.GetExampleFolderID()
	config := testAccCloudRegistry_properties(registryName, folderID, "DOCKER", "LOCAL",
		cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResourceAddr, &registry),
					resource.TestCheckResourceAttr(cloudRegistryResourceAddr,
						"properties."+cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue),
				),
			},
			{
				ResourceName:     cloudRegistryResourceAddr,
				ImportState:      true,
				ImportStateCheck: testAccCheckImportedCloudRegistryHasNoProperty(cloudRegistryDefaultPropertyKey),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResourceAddr, &registry),
					resource.TestCheckResourceAttr(cloudRegistryResourceAddr,
						"properties."+cloudRegistryDefaultPropertyKey, cloudRegistryDefaultPropertyValue),
					testAccCheckCloudRegistryPropertyOmittedByAPI(&registry, cloudRegistryDefaultPropertyKey),
				),
			},
		},
	})
}

func testAccCheckCloudRegistryPropertyOmittedByAPI(registry *cloudregistry.Registry, key string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if value, ok := registry.GetProperties()[key]; ok {
			return fmt.Errorf("expected GetRegistry to omit property %q, but it returned %q", key, value)
		}
		return nil
	}
}

func testAccCheckImportedCloudRegistryHasNoProperty(key string) resource.ImportStateCheckFunc {
	return func(states []*terraform.InstanceState) error {
		if len(states) != 1 {
			return fmt.Errorf("expected exactly one imported instance, got %d", len(states))
		}
		if value, ok := states[0].Attributes["properties."+key]; ok {
			return fmt.Errorf("expected imported state to carry no property %q, got %q", key, value)
		}
		return nil
	}
}

func testAccCheckCloudRegistryDestroy(t *testing.T, s *terraform.State) error {
	return checkCloudRegistryDestroyed(t, s, "")
}

func checkCloudRegistryDestroyed(t *testing.T, s *terraform.State, expectedID string) error {
	var root *terraform.ModuleState
	if s != nil {
		for _, module := range s.Modules {
			if module != nil && (len(module.Path) == 0 || (len(module.Path) == 1 && module.Path[0] == "root")) {
				root = module
				break
			}
		}
	}
	if root == nil {
		return fmt.Errorf("Registry CheckDestroy requires the root Terraform state")
	}
	for _, rs := range root.Resources {
		if rs == nil || rs.Type != "yandex_cloudregistry_registry" || rs.Primary == nil ||
			rs.Primary.ID == "" || (expectedID != "" && rs.Primary.ID != expectedID) {
			continue
		}
		config := test.ProviderConfig(t)
		if config.SDKv2 == nil {
			return fmt.Errorf("Registry provider SDK was not configured")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := cloudregistrysdk.NewRegistryClient(config.SDKv2).Get(ctx, &cloudregistry.GetRegistryRequest{
			RegistryId: rs.Primary.ID,
		})
		if code := status.Code(err); code != codes.NotFound {
			return fmt.Errorf("Registry CheckDestroy requires NotFound for the created ID, got %s", code)
		}
		return nil
	}
	if expectedID != "" {
		return fmt.Errorf("Registry CheckDestroy state must match the created ID")
	}
	return nil
}

func testAccCheckCloudRegistryExists(t *testing.T, n string, registry *cloudregistry.Registry) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)
		if config.SDKv2 == nil {
			return fmt.Errorf("Registry provider SDK was not configured")
		}

		found, err := cloudregistrysdk.NewRegistryClient(config.SDKv2).Get(context.Background(), &cloudregistry.GetRegistryRequest{
			RegistryId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("Cloud Registry %s not found", n)
		}

		*registry = *found
		return nil
	}
}

func testAccCheckCloudRegistryName(registry *cloudregistry.Registry, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if registry.Name != name {
			return fmt.Errorf("Wrong Cloud Registry name: expected '%s' got '%s'", name, registry.Name)
		}
		return nil
	}
}

func testAccCheckCloudRegistryLabel(registry *cloudregistry.Registry, key_label string, label string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if registry.Labels[key_label] != label {
			return fmt.Errorf("Wrong Cloud Registry test-label: expected '%s' got '%s'", label, registry.Labels[key_label])
		}
		return nil
	}
}

func testAccCheckCloudRegistryStatus(registry *cloudregistry.Registry, status string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		registryStatus := strings.ToLower(registry.Status.String())
		if registryStatus != status {
			return fmt.Errorf("Wrong Cloud Registry status: expected '%s' got '%s'", status, registryStatus)
		}
		return nil
	}
}

func testAccCheckCloudRegistryContainsLabel(registry *cloudregistry.Registry, key string, value string) resource.TestCheckFunc {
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

func testAccCheckCloudRegistryDescription(registry *cloudregistry.Registry, description string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if registry.Description != description {
			return fmt.Errorf("Wrong Cloud Registry description: expected '%s' got '%s'", description, registry.Description)
		}
		return nil
	}
}

func testAccCheckCloudRegistryDoesNotContainLabel(registry *cloudregistry.Registry, key string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if v, ok := registry.Labels[key]; ok {
			return fmt.Errorf("Expected no label for key '%s' but found one with value '%s'", key, v)
		}

		return nil
	}
}

func testAccCheckCloudRegistyIdsEqual(registryID *string, afterUpdateRegistryID *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if *registryID != *afterUpdateRegistryID {
			return fmt.Errorf("Cloud Registry id has changed: before '%s', after update '%s'", *registryID, *afterUpdateRegistryID)
		}

		return nil
	}
}

func testAccCloudRegistry_update(name, folderID, kind, typeName string) string {
	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "foobar" {
  name      = "%s"
  folder_id = "%s"
  kind      = "%s"
  type		= "%s"
  
  labels = {
    empty-label = "oh-look-theres-a-label-now"
    new-field   = "only-shows-up-when-updated"
  }
}
`, name, folderID, kind, typeName)
}

func testAccCloudRegistry_basic(name, folderID, kind, typeName, labelValue string) string {
	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "foobar" {
  name      = "%s"
  folder_id = "%s"
  kind      = "%s"
  type		= "%s"

  labels = {
    test-label = "%s"
  }
}
`, name, folderID, kind, typeName, labelValue)
}

func testAccCloudRegistry_properties(name, folderID, kind, typeName, propertyKey, propertyValue string) string {
	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "foobar" {
  name      = "%s"
  folder_id = "%s"
  kind      = "%s"
  type		= "%s"

  labels = {
    test-label = "my-init-value"
  }

  properties = {
    %s = "%s"
  }
}
`, name, folderID, kind, typeName, propertyKey, propertyValue)
}

func testAccCloudRegistry_propertiesEmpty(name, folderID, kind, typeName string) string {
	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "foobar" {
  name      = "%s"
  folder_id = "%s"
  kind      = "%s"
  type		= "%s"

  labels = {
    test-label = "my-init-value"
  }

  properties = {}
}
`, name, folderID, kind, typeName)
}

func testAccCloudRegistry_updateDescription(name, folderID, kind, typeName, description string) string {
	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "foobar" {
  name      = "%s"
  folder_id = "%s"
  kind      = "%s"
  type		= "%s"
  description = "%s"
  
}
`, name, folderID, kind, typeName, description)
}

func TestResourceIDValidation(t *testing.T) {
	ctx := context.Background()
	server := providerserver.NewProtocol6(yandex_framework.NewFrameworkProvider())()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	require.Empty(t, schemas.Diagnostics)
	resourceSchema := schemas.ResourceSchemas["yandex_cloudregistry_registry"]
	require.NotNil(t, resourceSchema)
	objectType := resourceSchema.ValueType().(tftypes.Object)

	for _, tc := range []struct {
		name      string
		id        interface{}
		wantError bool
	}{
		{name: "without_id"},
		{name: "with_id", id: "manually-assigned-id", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := make(map[string]tftypes.Value)
			for name, typ := range objectType.AttributeTypes {
				values[name] = tftypes.NewValue(typ, nil)
			}
			values["name"] = tftypes.NewValue(tftypes.String, "id-validation-test")
			values["kind"] = tftypes.NewValue(tftypes.String, "DOCKER")
			values["type"] = tftypes.NewValue(tftypes.String, "LOCAL")
			values["registry_id"] = tftypes.NewValue(tftypes.String, tc.id)
			config, err := tfprotov6.NewDynamicValue(objectType, tftypes.NewValue(objectType, values))
			require.NoError(t, err)
			response, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
				TypeName: "yandex_cloudregistry_registry",
				Config:   &config,
			})
			require.NoError(t, err)
			if !tc.wantError {
				require.Empty(t, response.Diagnostics)
				return
			}
			require.Len(t, response.Diagnostics, 1)
			require.Equal(t, tfprotov6.DiagnosticSeverityError, response.Diagnostics[0].Severity)
			require.Equal(t, "Invalid Configuration for Read-Only Attribute", response.Diagnostics[0].Summary)
			require.Equal(t, tftypes.NewAttributePath().WithAttributeName("registry_id"), response.Diagnostics[0].Attribute)
		})
	}
}

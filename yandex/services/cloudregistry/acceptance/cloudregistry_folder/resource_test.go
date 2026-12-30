package cloudregistry_folder

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	cloudregistry "github.com/yandex-cloud/go-genproto/yandex/cloud/cloudregistry/v1"
	cloudregistryv1sdk "github.com/yandex-cloud/go-sdk/v2/services/cloudregistry/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	cloudRegistryFolderResource = "yandex_cloudregistry_folder.test-folder"
	cloudRegistryFolderPath     = "/common-artifacts/some-folder"
)

func TestAccCloudRegistryFolder_basic(t *testing.T) {
	registryName := acctest.RandomWithPrefix("tf-registry")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			func(s *terraform.State) error { return testAccCheckCloudRegistryFolderDestroy(t, s) },
			func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistryFolderConfig(registryName, cloudRegistryFolderPath),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryFolderExists(t, cloudRegistryFolderResource),
					resource.TestCheckResourceAttrSet(cloudRegistryFolderResource, "id"),
					resource.TestCheckResourceAttrSet(cloudRegistryFolderResource, "artifact_id"),
					resource.TestCheckResourceAttrSet(cloudRegistryFolderResource, "registry_id"),
					resource.TestCheckResourceAttr(cloudRegistryFolderResource, "path", cloudRegistryFolderPath),
					resource.TestCheckResourceAttrSet(cloudRegistryFolderResource, "name"),
					resource.TestCheckResourceAttrSet(cloudRegistryFolderResource, "status"),
				),
			},
			{
				ResourceName:                         cloudRegistryFolderResource,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "artifact_id",
				ImportStateVerifyIgnore:              []string{"path", "registry_id", "with_history"},
			},
		},
	})
}

func testAccCloudRegistryFolderConfig(registryName, path string) string {
	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "test-registry" {
  name = "%s"
  kind = "DOCKER"
  type = "LOCAL"
}

resource "yandex_cloudregistry_folder" "test-folder" {
  registry_id = yandex_cloudregistry_registry.test-registry.id
  path        = "%s"
}
`, registryName, path)
}

func testAccCheckCloudRegistryFolderExists(t *testing.T, n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)

		found, err := cloudregistryv1sdk.NewArtifactClient(config.SDKv2).Get(context.Background(), &cloudregistry.GetArtifactRequest{
			ArtifactId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.GetId() != rs.Primary.ID {
			return fmt.Errorf("Cloud Registry folder %s not found", n)
		}

		foundByPath, err := cloudregistryv1sdk.NewArtifactClient(config.SDKv2).GetByPath(context.Background(), &cloudregistry.GetArtifactByPathRequest{
			RegistryId: rs.Primary.Attributes["registry_id"],
			Path:       rs.Primary.Attributes["path"],
		})
		if err != nil {
			return err
		}

		if foundByPath.GetId() != rs.Primary.ID {
			return fmt.Errorf("Cloud Registry folder %s not found by path", n)
		}

		return nil
	}
}

func testAccCheckCloudRegistryFolderDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_cloudregistry_folder" {
			continue
		}

		_, err := cloudregistryv1sdk.NewArtifactClient(config.SDKv2).Get(context.Background(), &cloudregistry.GetArtifactRequest{
			ArtifactId: rs.Primary.ID,
		})
		if err != nil {
			if grpcStatus, ok := status.FromError(err); ok && grpcStatus != nil && grpcStatus.Code() == codes.NotFound {
				continue
			} else if ok {
				return fmt.Errorf("error while requesting Yandex Cloud: grpc code error : %d, http message error: %s", grpcStatus.Code(), grpcStatus.Message())
			}

			return fmt.Errorf("Cloud Registry folder still exists")
		}

		return fmt.Errorf("Cloud Registry folder still exists")
	}

	return nil
}

func testAccCheckCloudRegistryDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_cloudregistry_registry" {
			continue
		}

		_, err := cloudregistryv1sdk.NewRegistryClient(config.SDKv2).Get(context.Background(), &cloudregistry.GetRegistryRequest{
			RegistryId: rs.Primary.ID,
		})

		if err != nil {
			if grpcStatus, ok := status.FromError(err); ok && grpcStatus != nil && grpcStatus.Code() == codes.NotFound {
				continue
			} else if ok {
				return fmt.Errorf("Error while requesting Yandex Cloud: grpc code error : %d, http message error: %s", grpcStatus.Code(), grpcStatus.Message())
			}
			return fmt.Errorf("Cloud Registry still exists")
		}
	}

	return nil
}

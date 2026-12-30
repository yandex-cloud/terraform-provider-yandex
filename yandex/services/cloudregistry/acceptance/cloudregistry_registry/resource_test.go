package cloudregistry_registry

import (
	"context"
	"fmt"
	"github.com/yandex-cloud/go-sdk/v2/services/cloudregistry/v1"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	cloudregistry "github.com/yandex-cloud/go-genproto/yandex/cloud/cloudregistry/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	cloudRegistryResource = "yandex_cloudregistry_registry.test-registry"
	cloudRegistryKind     = "DOCKER"
	cloudRegistryType     = "LOCAL"
)

func TestAccCloudRegistryRegistry_basic(t *testing.T) {
	registryName := acctest.RandomWithPrefix("tf-registry")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistryRegistryConfig(registryName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResource),
					resource.TestCheckResourceAttrSet(cloudRegistryResource, "id"),
					resource.TestCheckResourceAttrSet(cloudRegistryResource, "folder_id"),
					resource.TestCheckResourceAttr(cloudRegistryResource, "name", registryName),
					resource.TestCheckResourceAttr(cloudRegistryResource, "kind", cloudRegistryKind),
					resource.TestCheckResourceAttr(cloudRegistryResource, "type", cloudRegistryType),
					resource.TestCheckResourceAttrSet(cloudRegistryResource, "status"),
					resource.TestCheckResourceAttrSet(cloudRegistryResource, "created_at"),
				),
			},
			{
				ResourceName:      cloudRegistryResource,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccCloudRegistryRegistry_patternFilter(t *testing.T) {
	registryName := acctest.RandomWithPrefix("tf-registry")

	initialInclude := []string{"alpine/*", "nginx/*"}
	initialExclude := []string{"debian/*"}

	updatedInclude := []string{"alpine/*", "nginx/*", "busybox/*"}
	updatedExclude := []string{"debian/*", "ubuntu/*"}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckCloudRegistryDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRegistryRegistryConfigWithPatternFilter(registryName, initialInclude, initialExclude),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResource),
					resource.TestCheckResourceAttr(cloudRegistryResource, "pattern_filter.include_patterns.#", fmt.Sprint(len(initialInclude))),
					resource.TestCheckResourceAttr(cloudRegistryResource, "pattern_filter.exclude_patterns.#", fmt.Sprint(len(initialExclude))),
					testAccCheckCloudRegistryPatternFilter(t, cloudRegistryResource, initialInclude, initialExclude),
				),
			},
			{
				Config: testAccCloudRegistryRegistryConfigWithPatternFilter(registryName, updatedInclude, updatedExclude),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResource),
					resource.TestCheckResourceAttr(cloudRegistryResource, "pattern_filter.include_patterns.#", fmt.Sprint(len(updatedInclude))),
					resource.TestCheckResourceAttr(cloudRegistryResource, "pattern_filter.exclude_patterns.#", fmt.Sprint(len(updatedExclude))),
					testAccCheckCloudRegistryPatternFilter(t, cloudRegistryResource, updatedInclude, updatedExclude),
				),
			},
			{
				Config: testAccCloudRegistryRegistryConfigWithPatternFilter(registryName, updatedInclude, []string{}),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudRegistryExists(t, cloudRegistryResource),
					resource.TestCheckResourceAttr(cloudRegistryResource, "pattern_filter.include_patterns.#", fmt.Sprint(len(updatedInclude))),
					resource.TestCheckResourceAttr(cloudRegistryResource, "pattern_filter.exclude_patterns.#", "0"),
					testAccCheckCloudRegistryPatternFilter(t, cloudRegistryResource, updatedInclude, nil),
				),
			},
			{
				ResourceName:      cloudRegistryResource,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCloudRegistryRegistryConfig(registryName string) string {
	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "test-registry" {
  name = "%s"
  kind = "%s"
  type = "%s"
}
`, registryName, cloudRegistryKind, cloudRegistryType)
}

func testAccCloudRegistryRegistryConfigWithPatternFilter(registryName string, include, exclude []string) string {
	block := ""
	if include != nil || exclude != nil {
		lines := []string{"  pattern_filter = {"}
		if include != nil {
			lines = append(lines, fmt.Sprintf("    include_patterns = [%s]", quoteJoin(include)))
		}
		if exclude != nil {
			lines = append(lines, fmt.Sprintf("    exclude_patterns = [%s]", quoteJoin(exclude)))
		}
		lines = append(lines, "  }")
		block = strings.Join(lines, "\n")
	}

	return fmt.Sprintf(`
resource "yandex_cloudregistry_registry" "test-registry" {
  name = "%s"
  kind = "%s"
  type = "%s"

%s
}
`, registryName, cloudRegistryKind, cloudRegistryType, block)
}

func quoteJoin(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return `"` + strings.Join(items, `", "`) + `"`
}

func testAccCheckCloudRegistryPatternFilter(t *testing.T, n string, wantInclude, wantExclude []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		config := test.ProviderConfig(t)
		found, err := cloudregistrysdk.NewRegistryClient(config.SDKv2).Get(context.Background(), &cloudregistry.GetRegistryRequest{
			RegistryId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		gotInclude := append([]string(nil), found.GetPatternFilter().GetIncludePatterns()...)
		gotExclude := append([]string(nil), found.GetPatternFilter().GetExcludePatterns()...)
		want := func(v []string) []string {
			out := append([]string(nil), v...)
			sort.Strings(out)
			return out
		}
		sort.Strings(gotInclude)
		sort.Strings(gotExclude)

		if !reflect.DeepEqual(gotInclude, want(wantInclude)) {
			return fmt.Errorf("include_patterns mismatch: want %v, got %v", wantInclude, gotInclude)
		}
		if !reflect.DeepEqual(gotExclude, want(wantExclude)) {
			return fmt.Errorf("exclude_patterns mismatch: want %v, got %v", wantExclude, gotExclude)
		}

		return nil
	}
}

func testAccCheckCloudRegistryExists(t *testing.T, n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)

		found, err := cloudregistrysdk.NewRegistryClient(config.SDKv2).Get(context.Background(), &cloudregistry.GetRegistryRequest{
			RegistryId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.GetId() != rs.Primary.ID {
			return fmt.Errorf("Cloud Registry %s not found", n)
		}

		return nil
	}
}

func testAccCheckCloudRegistryDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_cloudregistry_registry" {
			continue
		}

		_, err := cloudregistrysdk.NewRegistryClient(config.SDKv2).Get(context.Background(), &cloudregistry.GetRegistryRequest{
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

		return fmt.Errorf("Cloud Registry still exists")
	}

	return nil
}

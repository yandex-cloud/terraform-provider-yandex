package yandex_iam_workload_identity_federated_credential_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1/workload"
	"github.com/yandex-cloud/go-sdk/v2"
	workloadsdk "github.com/yandex-cloud/go-sdk/v2/services/iam/v1/workload"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
)

// TestMain - add sweepers flag to the go test command
// important for sweepers run.

func TestAccIAMWorkloadIdentityFederatedCredential_UpgradeFromSDKv2(t *testing.T) {
	federationName := "wlif" + acctest.RandString(10)
	saName := "sa" + acctest.RandString(10)
	folderID := test.GetExampleFolderID()
	resourceName := "yandex_iam_workload_identity_federated_credential.acceptance"

	publishedSDK := test.PublishedProviderSDK(t)
	resource.Test(t, resource.TestCase{
		PreCheck: func() { test.AccPreCheck(t) },
		CheckDestroy: func(s *terraform.State) error {
			return testAccCheckWorkloadIdentityFederatedCredentialDestroy(publishedSDK, s)
		},
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"yandex": {
						VersionConstraint: "0.150.0",
						Source:            "yandex-cloud/yandex",
					},
				},
				Config: testAccWorkloadIdentityFederatedCredentialConfig(federationName, folderID, saName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckWorkloadIdentityFederatedCredentialExists(publishedSDK, resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "service_account_id"),
					resource.TestCheckResourceAttrSet(resourceName, "federation_id"),
					resource.TestCheckResourceAttr(resourceName, "external_subject_id", "test_external_subject_id"),
					resource.TestCheckResourceAttrSet(resourceName, "created_at"),
				),
			},
			{
				ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
				Config:                   testAccWorkloadIdentityFederatedCredentialConfig(federationName, folderID, saName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccIAMWorkloadIdentityFederatedCredential(t *testing.T) {
	federationName := "wlif" + acctest.RandString(10)
	saName := "sa" + acctest.RandString(10)
	folderID := test.GetExampleFolderID()
	resourceName := "yandex_iam_workload_identity_federated_credential.acceptance"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: func(s *terraform.State) error {
			return testAccCheckWorkloadIdentityFederatedCredentialDestroy(test.ProviderSDK(t), s)
		},
		Steps: []resource.TestStep{
			{
				Config: testAccWorkloadIdentityFederatedCredentialConfig(federationName, folderID, saName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckWorkloadIdentityFederatedCredentialExists(test.ProviderSDK(t), resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "service_account_id"),
					resource.TestCheckResourceAttrSet(resourceName, "federation_id"),
					resource.TestCheckResourceAttr(resourceName, "external_subject_id", "test_external_subject_id"),
					resource.TestCheckResourceAttrSet(resourceName, "created_at"),
				),
			},
		},
	})
}

func testAccCheckWorkloadIdentityFederatedCredentialExists(getSDK func() *sdk.SDK, r string) resource.TestCheckFunc {
	return func(s *terraform.State) error {

		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}
		_, err := workloadsdk.NewFederatedCredentialClient(getSDK()).Get(context.Background(), &workload.GetFederatedCredentialRequest{
			FederatedCredentialId: rs.Primary.ID,
		})

		return err
	}
}

func testAccCheckWorkloadIdentityFederatedCredentialDestroy(client func() *sdk.SDK, s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_iam_workload_identity_federated_credential" {
			continue
		}

		_, err := workloadsdk.NewFederatedCredentialClient(client()).Get(context.Background(), &workload.GetFederatedCredentialRequest{
			FederatedCredentialId: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("WLI federated credential still exists")
		}
	}

	return nil
}

func testAccWorkloadIdentityFederatedCredentialConfig(federationName, folderId, saName string) string {
	return fmt.Sprintf(`
resource "yandex_iam_workload_identity_oidc_federation" "acceptance" {
  name        = "%s"
  folder_id   = "%s"
  description = "test federation description"
  disabled    = false
  audiences   = ["aud"]
  issuer      = "https://test-issuer.example.com"
  jwks_url    = "https://test-issuer.example.com/jwks"
}

resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "test sa description"
}

resource "yandex_iam_workload_identity_federated_credential" "acceptance" {
  service_account_id  = "${yandex_iam_service_account.acceptance.id}"
  federation_id       = "${yandex_iam_workload_identity_oidc_federation.acceptance.id}"
  external_subject_id = "test_external_subject_id"
}
`, federationName, folderId, saName)
}

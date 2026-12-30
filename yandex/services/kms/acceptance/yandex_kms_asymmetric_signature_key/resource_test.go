package yandex_kms_asymmetric_signature_key_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	kms "github.com/yandex-cloud/go-genproto/yandex/cloud/kms/v1/asymmetricsignature"
	asymmetricsignaturesdk "github.com/yandex-cloud/go-sdk/v2/services/kms/v1/asymmetricsignature"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
)

func TestAccKMSAsymmetricSignatureKey_UpgradeFromSDKv2(t *testing.T) {
	t.Parallel()

	key1Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	key2Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	key3Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { test.AccPreCheck(t) },
		CheckDestroy: func(s *terraform.State) error { return testAccCheckKMSAsymmetricSignatureKeyDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"yandex": {
						VersionConstraint: "0.150.0",
						Source:            "yandex-cloud/yandex",
					},
				},
				Config: testAccKMSAsymmetricSignatureKey_basic(key1Name, key2Name, key3Name),
				Check: resource.ComposeTestCheckFunc(
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-a"),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-b"),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-c"),
				),
			},
			{
				ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
				Config:                   testAccKMSAsymmetricSignatureKey_basic(key1Name, key2Name, key3Name),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccKMSAsymmetricSignatureKey_basic(t *testing.T) {
	t.Parallel()

	var asymmetricSignatureKey1 kms.AsymmetricSignatureKey
	var asymmetricSignatureKey2 kms.AsymmetricSignatureKey
	var asymmetricSignatureKey3 kms.AsymmetricSignatureKey

	key1Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	key2Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	key3Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckKMSAsymmetricSignatureKeyDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccKMSAsymmetricSignatureKey_basic(key1Name, key2Name, key3Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckKMSAsymmetricSignatureKeyExists(t,
						"yandex_kms_asymmetric_signature_key.key-a", &asymmetricSignatureKey1),
					testAccCheckKMSAsymmetricSignatureKeyExists(t,
						"yandex_kms_asymmetric_signature_key.key-b", &asymmetricSignatureKey2),
					testAccCheckKMSAsymmetricSignatureKeyExists(t,
						"yandex_kms_asymmetric_signature_key.key-c", &asymmetricSignatureKey3),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-a"),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-b"),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-c"),
				),
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-a",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-b",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-c",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccKMSAsymmetricSignatureKey_deletion_protection(t *testing.T) {
	t.Parallel()

	var asymmetricSignatureKey1 kms.AsymmetricSignatureKey
	var asymmetricSignatureKey2 kms.AsymmetricSignatureKey
	var asymmetricSignatureKey3 kms.AsymmetricSignatureKey

	key1Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	key2Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	key3Name := fmt.Sprintf("tf-test-%s", acctest.RandString(10))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckKMSAsymmetricSignatureKeyDestroy(t, s) },

		Steps: []resource.TestStep{
			{
				Config: testAccKMSAsymmetricSignatureKey_deletion_protection(key1Name, key2Name, key3Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckKMSAsymmetricSignatureKeyExists(t,
						"yandex_kms_asymmetric_signature_key.key-a", &asymmetricSignatureKey1),
					testAccCheckKMSAsymmetricSignatureKeyExists(t,
						"yandex_kms_asymmetric_signature_key.key-b", &asymmetricSignatureKey2),
					testAccCheckKMSAsymmetricSignatureKeyExists(t,
						"yandex_kms_asymmetric_signature_key.key-c", &asymmetricSignatureKey3),
					test.AccCheckBoolValue("yandex_kms_asymmetric_signature_key.key-a", "deletion_protection", true),
					test.AccCheckBoolValue("yandex_kms_asymmetric_signature_key.key-b", "deletion_protection", false),
					test.AccCheckBoolValue("yandex_kms_asymmetric_signature_key.key-c", "deletion_protection", false),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-a"),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-b"),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-c"),
				),
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-a",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-b",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-c",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccKmsAsymmetricSignatureKeyDeletionProtection_update(key1Name, false),
				Check: resource.ComposeTestCheckFunc(
					test.AccCheckBoolValue("yandex_kms_asymmetric_signature_key.key-a", "deletion_protection", false),
				),
			},
		},
	})
}

func TestAccKMSAsymmetricSignatureKey_update(t *testing.T) {
	t.Parallel()

	var asymmetricSignatureKey1 kms.AsymmetricSignatureKey
	var asymmetricSignatureKey2 kms.AsymmetricSignatureKey
	var asymmetricSignatureKey3 kms.AsymmetricSignatureKey

	key1Name := acctest.RandomWithPrefix("tf-key-a")
	key2Name := acctest.RandomWithPrefix("tf-key-b")
	key3Name := acctest.RandomWithPrefix("tf-key-c")
	updatedKey1Name := key1Name + "-update"
	updatedKey2Name := key2Name + "-update"
	updatedKey3Name := key3Name + "-update"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckKMSAsymmetricSignatureKeyDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: testAccKMSAsymmetricSignatureKey_basic(key1Name, key2Name, key3Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckKMSAsymmetricSignatureKeyExists(t, "yandex_kms_asymmetric_signature_key.key-a", &asymmetricSignatureKey1),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-a", "name", key1Name),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-a", "description", "description for key-a"),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-a", "signature_algorithm", "RSA_2048_SIGN_PSS_SHA_256"),

					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey1, "tf-label", "tf-label-value-a"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey1, "empty-label", ""),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-a"),

					testAccCheckKMSAsymmetricSignatureKeyExists(t, "yandex_kms_asymmetric_signature_key.key-b", &asymmetricSignatureKey2),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-b", "name", key2Name),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-b", "description", "description for key-b"),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-b", "signature_algorithm", "RSA_4096_SIGN_PSS_SHA_256"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey2, "tf-label", "tf-label-value-b"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey2, "empty-label", ""),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-b"),

					testAccCheckKMSAsymmetricSignatureKeyExists(t, "yandex_kms_asymmetric_signature_key.key-c", &asymmetricSignatureKey3),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-c", "name", key3Name),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-c", "description", "description for key-c"),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-c", "signature_algorithm", "RSA_3072_SIGN_PSS_SHA_256"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey3, "tf-label", "tf-label-value-c"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey3, "empty-label", ""),
					test.AccCheckCreatedAtAttr("yandex_kms_asymmetric_signature_key.key-c"),
				),
			},
			{
				Config: testAccKMSAsymmetricSignatureKey_update(updatedKey1Name, updatedKey2Name, updatedKey3Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckKMSAsymmetricSignatureKeyExists(t, "yandex_kms_asymmetric_signature_key.key-a", &asymmetricSignatureKey1),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-a", "name", updatedKey1Name),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-a", "signature_algorithm", "RSA_2048_SIGN_PSS_SHA_256"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey1, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey1, "new-field", "only-shows-up-when-updated"),

					testAccCheckKMSAsymmetricSignatureKeyExists(t, "yandex_kms_asymmetric_signature_key.key-b", &asymmetricSignatureKey2),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-b", "name", updatedKey2Name),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-b", "signature_algorithm", "RSA_4096_SIGN_PSS_SHA_256"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey2, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey2, "new-field", "only-shows-up-when-updated"),

					testAccCheckKMSAsymmetricSignatureKeyExists(t, "yandex_kms_asymmetric_signature_key.key-c", &asymmetricSignatureKey3),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-c", "name", updatedKey3Name),
					resource.TestCheckResourceAttr("yandex_kms_asymmetric_signature_key.key-c", "signature_algorithm", "RSA_3072_SIGN_PSS_SHA_256"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey3, "empty-label", "oh-look-theres-a-label-now"),
					testAccCheckKMSAsymmetricSignatureKeyContainsLabel(&asymmetricSignatureKey3, "new-field", "only-shows-up-when-updated"),
				),
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-a",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateCheck:  test.CheckImportFolderID(test.GetExampleFolderID()),
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-b",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "yandex_kms_asymmetric_signature_key.key-c",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckKMSAsymmetricSignatureKeyDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_kms_asymmetric_signature_key" {
			continue
		}
		_, err := asymmetricsignaturesdk.NewAsymmetricSignatureKeyClient(config.SDKv2).Get(context.Background(), &kms.GetAsymmetricSignatureKeyRequest{
			KeyId: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("KMS AsymmetricSignatureKey still exists")
		}
	}

	return nil
}

func testAccCheckKMSAsymmetricSignatureKeyExists(t *testing.T, name string, asymmetricSignatureKey *kms.AsymmetricSignatureKey) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("Not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config := test.ProviderConfig(t)

		found, err := asymmetricsignaturesdk.NewAsymmetricSignatureKeyClient(config.SDKv2).Get(context.Background(), &kms.GetAsymmetricSignatureKeyRequest{
			KeyId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("KMS AsymmetricSignatureKey not found")
		}

		*asymmetricSignatureKey = *found

		return nil
	}
}

func testAccCheckKMSAsymmetricSignatureKeyContainsLabel(asymmetricSignatureKey *kms.AsymmetricSignatureKey, key string, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		v, ok := asymmetricSignatureKey.Labels[key]
		if !ok {
			return fmt.Errorf("Expected label with key '%s' not found", key)
		}
		if v != value {
			return fmt.Errorf("Incorrect label value for key '%s': expected '%s' but found '%s'", key, value, v)
		}
		return nil
	}
}

//revive:disable:var-naming
func testAccKMSAsymmetricSignatureKey_basic(key1Name, key2Name, key3Name string) string {
	return fmt.Sprintf(`
resource "yandex_kms_asymmetric_signature_key" "key-a" {
  name              = "%s"
  description       = "description for key-a"
  signature_algorithm = "RSA_2048_SIGN_PSS_SHA_256"

  labels = {
    tf-label    = "tf-label-value-a"
    empty-label = ""
  }
}

resource "yandex_kms_asymmetric_signature_key" "key-b" {
  name              = "%s"
  description       = "description for key-b"
  signature_algorithm = "RSA_4096_SIGN_PSS_SHA_256"

  labels = {
    tf-label    = "tf-label-value-b"
    empty-label = ""
  }
}

resource "yandex_kms_asymmetric_signature_key" "key-c" {
  name              = "%s"
  description       = "description for key-c"
  signature_algorithm = "RSA_3072_SIGN_PSS_SHA_256"

  labels = {
    tf-label    = "tf-label-value-c"
    empty-label = ""
  }
}

`, key1Name, key2Name, key3Name)
}

//revive:disable:var-naming
func testAccKMSAsymmetricSignatureKey_deletion_protection(key1Name, key2Name, key3Name string) string {
	return fmt.Sprintf(`
resource "yandex_kms_asymmetric_signature_key" "key-a" {
  name                = "%s"
  description         = "description for key-a"
  deletion_protection = true
}

resource "yandex_kms_asymmetric_signature_key" "key-b" {
  name                = "%s"
  description         = "description for key-b"
  deletion_protection = false

}

resource "yandex_kms_asymmetric_signature_key" "key-c" {
  name        = "%s"
  description = "description for key-c"
}

`, key1Name, key2Name, key3Name)
}

func testAccKmsAsymmetricSignatureKeyDeletionProtection_update(keyName string, deletionProtection bool) string {
	return fmt.Sprintf(`
resource "yandex_kms_asymmetric_signature_key" "key-a" {
  name                = "%s"
  description         = "update deletion protection for key-a"
  deletion_protection = "%t"
}
`, keyName, deletionProtection)
}

func testAccKMSAsymmetricSignatureKey_update(key1Name, key2Name, key3Name string) string {
	return fmt.Sprintf(`
resource "yandex_kms_asymmetric_signature_key" "key-a" {
  name              = "%s"
  description       = "description with update for key-a"

  labels = {
    empty-label = "oh-look-theres-a-label-now"
    new-field   = "only-shows-up-when-updated"
  }
}

resource "yandex_kms_asymmetric_signature_key" "key-b" {
  name              = "%s"
  description       = "description with update for key-b"
  signature_algorithm = "RSA_4096_SIGN_PSS_SHA_256"

  labels = {
    empty-label = "oh-look-theres-a-label-now"
    new-field   = "only-shows-up-when-updated"
  }
}

resource "yandex_kms_asymmetric_signature_key" "key-c" {
  name              = "%s"
  description       = "description with update for key-c"
  signature_algorithm = "RSA_3072_SIGN_PSS_SHA_256"

  labels = {
    empty-label = "oh-look-theres-a-label-now"
    new-field   = "only-shows-up-when-updated"
  }
}
`, key1Name, key2Name, key3Name)
}

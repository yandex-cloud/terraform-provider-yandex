package acceptance

import (
	"context"
	"fmt"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/vault/helper/pgpkeys"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
	iamsdk "github.com/yandex-cloud/go-sdk/v2/services/iam/v1"
	svc_iam "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/pluginsdk"
	svc_lockbox "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/lockbox/pluginsdk"
)

// Test that a service account API key can be created and destroyed
func TestAccServiceAccountAPIKey_basic(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountAPIKeyDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceAccountAPIKeyConfig(accountName, accountDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", "description for test"),
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"),
					statecheck.CheckCreatedAtAttr(resourceName),
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfig_update(accountName, accountDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", "other description for test"),
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"),
					statecheck.CheckCreatedAtAttr(resourceName),
				),
			},
		},
	})
}

func TestAccServiceAccountAPIKey_multi_scoped(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountAPIKeyDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceAccountAPIKeyConfigScoped(accountName, accountDesc, `["yc.ydb.topics.manage", "yc.ydb.tables.manage", "yc.postbox.send"]`),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", "description for test"),
					resource.TestCheckResourceAttr(resourceName, "scopes.0", "yc.ydb.topics.manage"),
					resource.TestCheckResourceAttr(resourceName, "scopes.1", "yc.ydb.tables.manage"),
					resource.TestCheckResourceAttr(resourceName, "scopes.2", "yc.postbox.send"),
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"),
					statecheck.CheckCreatedAtAttr(resourceName),
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigScoped(accountName, accountDesc, `["yc.postbox.send"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "scopes.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "scopes.0", "yc.postbox.send"),
					resource.TestCheckResourceAttr(resourceName, "scope", "yc.postbox.send"),
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigScoped(accountName, accountDesc, `["yc.ydb.topics.manage", "yc.ydb.tables.manage"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "scope", ""),
					resource.TestCheckResourceAttr(resourceName, "scopes.#", "2"),
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", "description for test"),
					resource.TestCheckResourceAttr(resourceName, "scopes.0", "yc.ydb.topics.manage"),
					resource.TestCheckResourceAttr(resourceName, "scopes.1", "yc.ydb.tables.manage"),
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"),
					statecheck.CheckCreatedAtAttr(resourceName),
				),
			},
		},
	})
}

func TestAccServiceAccountAPIKey_expired(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountAPIKeyDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceAccountAPIKeyConfigExpired(accountName, accountDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", "description for test"),
					resource.TestCheckResourceAttr(resourceName, "expires_at", "2099-11-11T22:33:44Z"),
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"),
					statecheck.CheckCreatedAtAttr(resourceName),
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigExpired_update(accountName, accountDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", "description for test"),
					resource.TestCheckResourceAttr(resourceName, "expires_at", "2098-11-11T22:33:44Z"),
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"),
					statecheck.CheckCreatedAtAttr(resourceName),
				),
			},
		},
	})
}

func TestAccServiceAccountAPIKey_encrypted(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	publicKey := pgpkeys.TestPubKey1
	fingerprints, _ := pgpkeys.GetFingerprints([]string{publicKey}, nil)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountAPIKeyDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceAccountAPIKeyConfigEncrypted(accountName, accountDesc, publicKey),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", "description for test"),
					resource.TestCheckResourceAttr(resourceName, "key_fingerprint", fingerprints[0]),
					resource.TestCheckResourceAttrSet(resourceName, "encrypted_secret_key"),
					resource.TestCheckNoResourceAttr(resourceName, "secret_key"),
					testDecryptKeyAndTest(resourceName, "encrypted_secret_key", pgpkeys.TestPrivKey1),
				),
			},
		},
	})
}

func TestAccServiceAccountAPIKey_output_to_lockbox_on_create(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	lockboxVersionID := ""
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountAPIKeyDestroy,
		Steps: []resource.TestStep{
			{
				// output_to_lockbox is defined, so sensitive fields are stored in Lockbox
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, svc_lockbox.TestAccOutputToLockbox(
					"yandex_lockbox_secret.target_secret.id", "secret_key", "secretKeyIsHere",
				)),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "secret_key", ""),
					resource.TestCheckResourceAttrSet(resourceName, svc_iam.LockboxOutputVersionIdAttr),
					func(s *terraform.State) error {
						// get Lockbox version ID, to check later
						versionID, err := statecheck.ResourceAttrValue(s, resourceName, svc_iam.LockboxOutputVersionIdAttr)
						lockboxVersionID = versionID
						return err
					},
				),
			},
			{
				// output_to_lockbox is removed, so secret_key value is restored from the Lockbox secret to the state, and Lockbox version is deleted
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"), // value recovered from lockbox
					func(s *terraform.State) error {
						return suite.testAccCheckLockboxVersionDestroyed(s, "yandex_lockbox_secret.target_secret", lockboxVersionID)
					},
				),
			},
		},
	})
}

func TestAccServiceAccountAPIKey_output_to_lockbox_on_destroy(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	lockboxVersionID := ""
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountAPIKeyDestroy,
		Steps: []resource.TestStep{
			{
				// output_to_lockbox is defined, so sensitive fields are stored in Lockbox
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, svc_lockbox.TestAccOutputToLockbox(
					"yandex_lockbox_secret.target_secret.id", "secret_key", "secretKeyIsHere",
				)),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						// get Lockbox version ID, to check later
						versionID, err := statecheck.ResourceAttrValue(s, resourceName, svc_iam.LockboxOutputVersionIdAttr)
						lockboxVersionID = versionID
						return err
					},
				),
			},
			{
				// IAM key is removed, so Lockbox version is destroyed
				Config: testAccServiceAccountKeyConfigJustSecret(accountName),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						return suite.testAccCheckLockboxVersionDestroyed(s, "yandex_lockbox_secret.target_secret", lockboxVersionID)
					},
				),
			},
		},
	})
}

func TestAccServiceAccountAPIKey_output_to_lockbox_added_and_removed(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	originalSecretKey := ""
	lockboxVersionID := ""
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountAPIKeyDestroy,
		Steps: []resource.TestStep{
			{
				// initially, output_to_lockbox is not defined
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, ""),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckServiceAccountAPIKeyExists(resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "secret_key"),
					func(s *terraform.State) error {
						// get secret_key, to compare later
						secretKey, err := statecheck.ResourceAttrValue(s, resourceName, "secret_key")
						originalSecretKey = secretKey
						return err
					},
				),
			},
			{
				// output_to_lockbox is added, so secret_key value is moved from the state (which is cleared) to Lockbox
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, svc_lockbox.TestAccOutputToLockbox(
					"yandex_lockbox_secret.target_secret.id", "secret_key", "secretKeyIsHere",
				)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "secret_key", ""), // value is cleared
					resource.TestCheckResourceAttrSet(resourceName, svc_iam.LockboxOutputVersionIdAttr),
					func(s *terraform.State) error {
						// get Lockbox version ID, to check later
						versionID, err := statecheck.ResourceAttrValue(s, resourceName, svc_iam.LockboxOutputVersionIdAttr)
						lockboxVersionID = versionID
						return err
					},
				),
			},
			{
				// output_to_lockbox is removed, so secret_key value is restored from the Lockbox secret to the state, and Lockbox version is deleted
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, ""),
				Check: resource.ComposeTestCheckFunc(
					statecheck.CheckResourceAttrWithValueFactory(resourceName, "secret_key", func() string {
						return originalSecretKey
					}),
					func(s *terraform.State) error {
						return suite.testAccCheckLockboxVersionDestroyed(s, "yandex_lockbox_secret.target_secret", lockboxVersionID)
					},
				),
			},
		},
	})
}

func TestAccServiceAccountAPIKey_output_to_lockbox_updated_secret(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	originalSecretKey := ""
	lockboxVersionID1 := ""
	lockboxVersionID2 := ""
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountKeyDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, ""),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						// get secret_key, to compare later
						secretKey, err := statecheck.ResourceAttrValue(s, resourceName, "secret_key")
						originalSecretKey = secretKey
						return err
					},
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, svc_lockbox.TestAccOutputToLockbox(
					"yandex_lockbox_secret.target_secret.id", "secret_key", "privateKeyIsHere",
				)),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						// get Lockbox version ID, to check later
						versionID, err := statecheck.ResourceAttrValue(s, resourceName, svc_iam.LockboxOutputVersionIdAttr)
						lockboxVersionID1 = versionID
						return err
					},
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, svc_lockbox.TestAccOutputToLockbox(
					"yandex_lockbox_secret.target_secret_2.id", "secret_key", "privateKeyIsHere", // changed secret
				)),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						return suite.testAccCheckLockboxVersionDestroyed(s, "yandex_lockbox_secret.target_secret", lockboxVersionID1)
					},
					func(s *terraform.State) error {
						// get the new Lockbox version ID, to check later
						versionID, err := statecheck.ResourceAttrValue(s, resourceName, svc_iam.LockboxOutputVersionIdAttr)
						lockboxVersionID2 = versionID
						if lockboxVersionID1 == lockboxVersionID2 {
							return fmt.Errorf("a new version should have been created, but got the same version %s", lockboxVersionID1)
						}
						return err
					},
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, ""),
				Check: resource.ComposeTestCheckFunc(
					statecheck.CheckResourceAttrWithValueFactory(resourceName, "secret_key", func() string {
						return originalSecretKey
					}),
					func(s *terraform.State) error {
						return suite.testAccCheckLockboxVersionDestroyed(s, "yandex_lockbox_secret.target_secret_2", lockboxVersionID2)
					},
				),
			},
		},
	})
}

// This test is almost equal to the previous one, but here we change entries
func TestAccServiceAccountAPIKey_output_to_lockbox_updated_entries(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	resourceName := "yandex_iam_service_account_api_key.acceptance"
	accountName := "sa" + acctest.RandString(10)
	accountDesc := "Terraform Test"
	originalSecretKey := ""
	lockboxVersionID1 := ""
	lockboxVersionID2 := ""
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckServiceAccountKeyDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, ""),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						// get secret_key, to compare later
						privateKey, err := statecheck.ResourceAttrValue(s, resourceName, "secret_key")
						originalSecretKey = privateKey
						return err
					},
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, svc_lockbox.TestAccOutputToLockbox(
					"yandex_lockbox_secret.target_secret.id", "secret_key", "privateKeyIsHere",
				)),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						// get Lockbox version ID, to check later
						versionID, err := statecheck.ResourceAttrValue(s, resourceName, svc_iam.LockboxOutputVersionIdAttr)
						lockboxVersionID1 = versionID
						return err
					},
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, svc_lockbox.TestAccOutputToLockbox(
					"yandex_lockbox_secret.target_secret.id", "secret_key", "nowIsHere", // changed entry key
				)),
				Check: resource.ComposeTestCheckFunc(
					func(s *terraform.State) error {
						return suite.testAccCheckLockboxVersionDestroyed(s, "yandex_lockbox_secret.target_secret", lockboxVersionID1)
					},
					func(s *terraform.State) error {
						// get the new Lockbox version ID, to check later
						versionID, err := statecheck.ResourceAttrValue(s, resourceName, svc_iam.LockboxOutputVersionIdAttr)
						lockboxVersionID2 = versionID
						if lockboxVersionID1 == lockboxVersionID2 {
							return fmt.Errorf("a new version should have been created, but got the same version %s", lockboxVersionID1)
						}
						return err
					},
				),
			},
			{
				Config: testAccServiceAccountAPIKeyConfigOutputToLockbox(accountName, accountDesc, ""),
				Check: resource.ComposeTestCheckFunc(
					statecheck.CheckResourceAttrWithValueFactory(resourceName, "secret_key", func() string {
						return originalSecretKey
					}),
					func(s *terraform.State) error {
						return suite.testAccCheckLockboxVersionDestroyed(s, "yandex_lockbox_secret.target_secret", lockboxVersionID2)
					},
				),
			},
		},
	})
}

func (suite testSuite) testAccCheckServiceAccountAPIKeyDestroy(s *terraform.State) error {
	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return configErr
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_iam_service_account_api_key" {
			continue
		}

		client := iamsdk.NewApiKeyClient(config.SDK)

		_, err := client.Get(context.Background(), &iam.GetApiKeyRequest{
			ApiKeyId: rs.Primary.ID,
		})
		if err == nil {
			return fmt.Errorf("ServiceAccountAPIKey still exists")
		}
	}

	return nil
}

func (suite testSuite) testAccCheckServiceAccountAPIKeyExists(r string) resource.TestCheckFunc {
	return func(s *terraform.State) error {

		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}
		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		client := iamsdk.NewApiKeyClient(config.SDK)

		_, err := client.Get(context.Background(), &iam.GetApiKeyRequest{
			ApiKeyId: rs.Primary.ID,
		})

		return err
	}
}

func testAccServiceAccountAPIKeyConfig(name, desc string) string {
	return fmt.Sprintf(`
resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "%s"
}

resource "yandex_iam_service_account_api_key" "acceptance" {
  service_account_id = "${yandex_iam_service_account.acceptance.id}"
  description        = "description for test"
}
`, name, desc)
}

func testAccServiceAccountAPIKeyConfig_update(name, desc string) string {
	return fmt.Sprintf(`
resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "%s"
}

resource "yandex_iam_service_account_api_key" "acceptance" {
  service_account_id = "${yandex_iam_service_account.acceptance.id}"
  description        = "other description for test"
}
`, name, desc)
}

func testAccServiceAccountAPIKeyConfigScoped(name, desc, scopes string) string {
	return fmt.Sprintf(`
resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "%s"
}

resource "yandex_iam_service_account_api_key" "acceptance" {
  service_account_id = "${yandex_iam_service_account.acceptance.id}"
  description        = "description for test"
  scopes             = %s
}
`, name, desc, scopes)
}

func testAccServiceAccountAPIKeyConfigExpired(name, desc string) string {
	return fmt.Sprintf(`
resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "%s"
}

resource "yandex_iam_service_account_api_key" "acceptance" {
  service_account_id = "${yandex_iam_service_account.acceptance.id}"
  description        = "description for test"
  expires_at   		 = "2099-11-11T22:33:44Z"
}
`, name, desc)
}

func testAccServiceAccountAPIKeyConfigExpired_update(name, desc string) string {
	return fmt.Sprintf(`
resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "%s"
}

resource "yandex_iam_service_account_api_key" "acceptance" {
  service_account_id = "${yandex_iam_service_account.acceptance.id}"
  description        = "description for test"
  expires_at   		 = "2098-11-11T22:33:44Z"
}
`, name, desc)
}

func testAccServiceAccountAPIKeyConfigEncrypted(name, desc, key string) string {
	return fmt.Sprintf(`
resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "%s"
}

resource "yandex_iam_service_account_api_key" "acceptance" {
  service_account_id = "${yandex_iam_service_account.acceptance.id}"
  description        = "description for test"
  pgp_key            = <<EOF
%s
EOF
}
`, name, desc, key)
}

func testAccServiceAccountAPIKeyConfigOutputToLockbox(name, desc, outputBlock string) string {
	return fmt.Sprintf(`
resource "yandex_lockbox_secret" "target_secret" {
  name = "%s"
}

resource "yandex_lockbox_secret" "target_secret_2" {
  name = "%s"
}

resource "yandex_iam_service_account" "acceptance" {
  name        = "%s"
  description = "%s"
}

resource "yandex_iam_service_account_api_key" "acceptance" {
  service_account_id = "${yandex_iam_service_account.acceptance.id}"
  description        = "description for test"

  %s
}
`, name, name, name, desc, outputBlock)
}

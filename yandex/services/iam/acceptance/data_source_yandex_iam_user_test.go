package acceptance

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/acceptanceenv"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
	iamsdk "github.com/yandex-cloud/go-sdk/v2/services/iam/v1"
)

//revive:disable:var-naming
func TestAccDataSourceYandexLogin_byLogin(t *testing.T) {
	suite := testSuite{t: t}
	testLogin1 := acceptanceenv.UserLogin1()
	testLogin2 := acceptanceenv.UserLogin2()
	var user1 iam.UserAccount
	var user2 iam.UserAccount

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckYandexLogin(testLogin1, testLogin2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.foo", "id"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.foo", "user_id"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.foo", "default_email"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.bar", "id"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.bar", "user_id"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.bar", "default_email"),
					suite.testAccDataSourceYandexLoginExists("data.yandex_iam_user.foo", &user1),
					suite.testAccDataSourceYandexLoginExists("data.yandex_iam_user.bar", &user2),
					testAccDataSourceYandexLoginHasLogin(&user1, testLogin1),
					testAccDataSourceYandexLoginHasLogin(&user2, testLogin2),
				),
			},
		},
	})
}

func TestAccDataSourceYandexLogin_byUserID(t *testing.T) {
	suite := testSuite{t: t}
	testID1 := acceptanceenv.UserID1()
	testID2 := acceptanceenv.UserID2()
	var user1 iam.UserAccount
	var user2 iam.UserAccount

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckYandexUserID(testID1, testID2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.foo", "id"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.foo", "login"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.foo", "default_email"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.bar", "id"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.bar", "login"),
					resource.TestCheckResourceAttrSet("data.yandex_iam_user.bar", "default_email"),
					suite.testAccDataSourceYandexLoginExists("data.yandex_iam_user.foo", &user1),
					suite.testAccDataSourceYandexLoginExists("data.yandex_iam_user.bar", &user2),
					testAccDataSourceYandexLoginHasID(&user1, testID1),
					testAccDataSourceYandexLoginHasID(&user2, testID2),
				),
			},
		},
	})
}

func TestAccDataSourceYandexLogin_invalidLogin(t *testing.T) {
	invalidLogin1 := acctest.RandomWithPrefix("some-login")
	invalidLogin2 := acctest.RandomWithPrefix("some-login")

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		Steps: []resource.TestStep{
			{
				Config:      testAccCheckYandexLogin(invalidLogin1, invalidLogin2),
				ExpectError: regexp.MustCompile("login not found"),
			},
		},
	})
}

func (suite testSuite) testAccDataSourceYandexLoginExists(n string, user *iam.UserAccount) resource.TestCheckFunc {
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

		client := iamsdk.NewUserAccountClient(config.SDK)

		found, err := client.Get(context.Background(), &iam.GetUserAccountRequest{
			UserAccountId: rs.Primary.ID,
		})

		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("User not found")
		}

		*user = *found

		return nil
	}
}

func testAccDataSourceYandexLoginHasLogin(user *iam.UserAccount, login string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		yaUser := user.GetYandexPassportUserAccount()

		if yaUser == nil {
			return fmt.Errorf("not Yandex passport user account")
		}

		if yaUser.Login != login {
			return fmt.Errorf("Expect login of user account %s, got %s", login, yaUser.Login)
		}

		return nil
	}
}

func testAccDataSourceYandexLoginHasID(user *iam.UserAccount, id string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if user.Id != id {
			return fmt.Errorf("Expect id of user account %s, got %s", id, user.Id)
		}

		return nil
	}
}

func testAccCheckYandexLogin(login1, login2 string) string {
	return fmt.Sprintf(`
data "yandex_iam_user" "foo" {
  login = "%s"
}

data "yandex_iam_user" "bar" {
  login = "%s"
}
`, login1, login2)
}

func testAccCheckYandexUserID(userID1, userID2 string) string {
	return fmt.Sprintf(`
data "yandex_iam_user" "foo" {
  user_id = "%s"
}

data "yandex_iam_user" "bar" {
  user_id = "%s"
}
`, userID1, userID2)
}

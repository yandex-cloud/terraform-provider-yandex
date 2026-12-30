package yandex_datasphere_community_iam_binding_test

import (
	"context"
	"fmt"
	iamhelpers "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testhelpers"
	"reflect"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	dataspheresdk "github.com/yandex-cloud/go-sdk/v2/services/datasphere/v2"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	fixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/datasphere/testfixtures"
)

// TestMain - add sweepers flag to the go test command
// important for sweepers run.

func TestAccDatasphereCommunityResourceIamBinding(t *testing.T) {
	var (
		communityName = test.ResourceName(63)

		userID = "allUsers"
		role   = "datasphere.community-projects.viewer"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             fixtures.AccCheckCommunityDestroy(func() fixtures.CommunityClient { return communityClient(t) }),
		Steps: []resource.TestStep{
			{
				Config: testAccCommunityIamBindingConfig(communityName, role, userID),
				Check: resource.ComposeTestCheckFunc(
					fixtures.CommunityExists(func() fixtures.CommunityClient { return communityClient(t) }, fixtures.CommunityResourceName),
					testAccCheckCommunityIam(t, fixtures.CommunityResourceName, role, []string{"system:" + userID}),
				),
			},
			{
				ResourceName:                         "yandex_datasphere_community_iam_binding.test-community-binding",
				ImportStateIdFunc:                    iamhelpers.ImportIamBindingIdFunc(fixtures.CommunityResourceName, role),
				ImportState:                          true,
				ImportStateVerifyIdentifierAttribute: "community_id",
			},
		},
	})
}

func testAccCommunityIamBindingConfig(name, role, userID string) string {
	return fmt.Sprintf(`
resource "yandex_datasphere_community" "test-community" {
  name = "%s"
  billing_account_id = "%s"
  organization_id = "%s"
}

resource "yandex_datasphere_community_iam_binding" "test-community-binding" {
  role = "%s"
  members = ["system:%s"]
  community_id = yandex_datasphere_community.test-community.id
}
`, name, test.GetBillingAccountId(), test.GetExampleOrganizationID(), role, userID)
}

func testAccCheckCommunityIam(t *testing.T, resourceName, role string, members []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := test.ProviderConfig(t)

		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("can't find %s in state", resourceName)
		}
		bindings, err := dataspheresdk.NewCommunityClient(config.SDKv2).ListAccessBindings(context.Background(), &access.ListAccessBindingsRequest{
			ResourceId: rs.Primary.ID,
		})
		if err != nil {
			return fmt.Errorf("get access bindings for resource id(%s):  %w", rs.Primary.ID, err)
		}

		var roleMembers []string
		for _, binding := range bindings.AccessBindings {
			if binding.RoleId == role {
				member := binding.Subject.Type + ":" + binding.Subject.Id
				roleMembers = append(roleMembers, member)
			}
		}
		sort.Strings(members)
		sort.Strings(roleMembers)

		if reflect.DeepEqual(members, roleMembers) {
			return nil
		}

		return fmt.Errorf("Binding found but expected members is %v, got %v", members, roleMembers)
	}
}

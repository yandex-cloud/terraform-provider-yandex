package acceptance

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/acceptanceenv"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/organizationmanager/v1"
	organizationmanagersdk "github.com/yandex-cloud/go-sdk/v2/services/organizationmanager/v1"
	svc_organization_manager "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/organizationmanager/pluginsdk"
)

// Test that an IAM member can be applied to a Group.
func TestAccOrganizationManagerGroupIamMember_basic(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	role := "viewer"
	userID := acceptanceenv.UserID1()

	groupInfo := newGroupInfo()
	groupResourceName := groupInfo.getResourceName(true)
	var group organizationmanager.Group

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			// Apply an IAM member
			{
				Config: testAccOrganizationManagerGroup(groupInfo) +
					testAccGroupAssociateMemberBasic(groupResourceName, role, userID),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckGroupExists(groupResourceName, &group),
					suite.testAccCheckGroupIam(
						&group,
						role,
						[]string{"userAccount:" + userID})),
			},
			groupIamMemberImportStep(
				"yandex_organizationmanager_group_iam_member.acceptance",
				&group,
				role,
				userID),
		},
	})
}

// Test that an IAM member can work with existing bindings.
func TestAccOrganizationManagerGroupIamMember_existingBinding(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	role := "viewer"
	userID := acceptanceenv.UserID1()
	userID2 := acceptanceenv.UserID2()

	groupInfo := newGroupInfo()
	groupResourceName := groupInfo.getResourceName(true)
	var group organizationmanager.Group

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			// Add an access binding for the first user.
			{
				Config: testAccOrganizationManagerGroup(groupInfo),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckGroupExists(groupResourceName, &group),
					func(state *terraform.State) error {
						return suite.testAccGroupAddAccessBinding(group.Id, role, userID)
					},
					suite.testAccCheckGroupIam(
						&group,
						role,
						[]string{
							"userAccount:" + userID,
						}),
				),
			},
			// Apply an IAM binding, ensure previously added binding is respected by yandex_organizationmanager_group_iam_member.
			{
				Config: testAccOrganizationManagerGroup(groupInfo) +
					testAccGroupAssociateMemberBasic(groupResourceName, role, userID2),
				Check: suite.testAccCheckGroupIam(
					&group,
					role,
					[]string{
						"userAccount:" + userID,
						"userAccount:" + userID2,
					}),
			},
			// Remove an access binding for the first user as it will not be removed by the
			// yandex_organizationmanager_group_iam_member in a way it is done by
			// yandex_organizationmanager_group_iam_binding resource.
			{
				Config: testAccOrganizationManagerGroup(groupInfo),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckGroupIam(
						&group,
						role,
						[]string{
							"userAccount:" + userID,
						}),
				),
			},
		},
	})
}

// Test that an IAM member can change role.
func TestAccOrganizationManagerGroupIamMember_changeRole(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	role1 := "viewer"
	role2 := "editor"
	userID := acceptanceenv.UserID1()

	groupInfo := newGroupInfo()
	groupResourceName := groupInfo.getResourceName(true)
	var group organizationmanager.Group

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			// Apply an IAM member
			{
				Config: testAccOrganizationManagerGroup(groupInfo) +
					testAccGroupAssociateMemberBasic(groupResourceName, role1, userID),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckGroupExists(groupResourceName, &group),
					suite.testAccCheckGroupIam(
						&group,
						role1,
						[]string{"userAccount:" + userID})),
			},
			// Apply an IAM member
			{
				Config: testAccOrganizationManagerGroup(groupInfo) +
					testAccGroupAssociateMemberBasic(groupResourceName, role2, userID),
				Check: suite.testAccCheckGroupIam(
					&group,
					role2,
					[]string{"userAccount:" + userID}),
			},
			groupIamMemberImportStep(
				"yandex_organizationmanager_group_iam_member.acceptance",
				&group,
				role2,
				userID),
		},
	})
}

// Test that an IAM member can change users.
func TestAccOrganizationManagerGroupIamMember_changeUser(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	role := "viewer"
	userID1 := acceptanceenv.UserID1()
	userID2 := acceptanceenv.UserID2()

	groupInfo := newGroupInfo()
	groupResourceName := groupInfo.getResourceName(true)
	var group organizationmanager.Group

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			// Apply an IAM member
			{
				Config: testAccOrganizationManagerGroup(groupInfo) +
					testAccGroupAssociateMemberBasic(groupResourceName, role, userID1),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckGroupExists(groupResourceName, &group),
					suite.testAccCheckGroupIam(
						&group,
						role,
						[]string{
							"userAccount:" + userID1,
						})),
			},
			// Apply an IAM member
			{
				Config: testAccOrganizationManagerGroup(groupInfo) +
					testAccGroupAssociateMemberBasic(groupInfo.getResourceName(true), role, userID2),
				Check: suite.testAccCheckGroupIam(
					&group,
					role,
					[]string{"userAccount:" + userID2}),
			},
			groupIamMemberImportStep(
				"yandex_organizationmanager_group_iam_member.acceptance",
				&group,
				role,
				userID2),
		},
	})
}

// Test that an IAM member can be applied to two users in one Group.
func TestAccOrganizationManagerGroupIamMember_separateMembers(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	role := "viewer"
	userID1 := acceptanceenv.UserID1()
	userID2 := acceptanceenv.UserID2()

	groupInfo := newGroupInfo()
	groupResourceName := groupInfo.getResourceName(true)
	var group organizationmanager.Group

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			// Apply two IAM members. Check that both records are visible.
			{
				Config: testAccOrganizationManagerGroup(groupInfo) +
					testAccGroupTwoIamMembers(
						groupResourceName,
						role,
						userID1,
						userID2,
						"acceptance1",
						"acceptance2"),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckGroupExists(groupResourceName, &group),
					suite.testAccCheckGroupIam(
						&group,
						role,
						[]string{
							"userAccount:" + userID1,
							"userAccount:" + userID2,
						})),
			},
			groupIamMemberImportStep(
				"yandex_organizationmanager_group_iam_member.acceptance1",
				&group,
				role,
				userID1),
			groupIamMemberImportStep(
				"yandex_organizationmanager_group_iam_member.acceptance2",
				&group,
				role,
				userID2),
		},
	})
}

func testAccGroupAssociateMemberBasic(groupResourceName, role, userID string) string {
	return fmt.Sprintf(`
resource "yandex_organizationmanager_group_iam_member" "acceptance" {
  group_id = %s.id
  role     = "%s"
  member   = "userAccount:%s"
}
`, groupResourceName, role, userID)
}

func testAccGroupTwoIamMembers(groupResourceName, role, userID1, userID2, member1, member2 string) string {
	return fmt.Sprintf(`
resource "yandex_organizationmanager_group_iam_member" "%[1]s" {
  group_id = %[3]s.id
  role     = "%[4]s"
  member   = "userAccount:%[5]s"
}
resource "yandex_organizationmanager_group_iam_member" "%[2]s" {
  group_id = %[3]s.id
  role     = "%[4]s"
  member   = "userAccount:%[6]s"
}
`, member1, member2, groupResourceName, role, userID1, userID2)
}

func groupIamMemberImportStep(resourceName string, group *organizationmanager.Group, role, userID string) resource.TestStep {
	return resource.TestStep{
		ResourceName: resourceName,
		ImportStateIdFunc: func(s *terraform.State) (string, error) {
			return group.Id + "," + role + "," + "userAccount:" + userID, nil
		},
		ImportState:                          true,
		ImportStateVerifyIdentifierAttribute: "group_id",
	}
}

func (suite testSuite) testAccCheckGroupIam(group *organizationmanager.Group, role string, members []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		bindings, err := svc_organization_manager.GetGroupAccessBindings(config.Context(), config, group.Id)
		if err != nil {
			return err
		}

		var roleMembers []string
		for _, binding := range bindings {
			if binding.RoleId == role {
				member := binding.Subject.Type + ":" + binding.Subject.Id
				roleMembers = append(roleMembers, member)
			}
		}
		sort.Strings(members)
		sort.Strings(roleMembers)

		if len(members) == 0 && len(roleMembers) == 0 {
			return nil
		}

		if reflect.DeepEqual(members, roleMembers) {
			return nil
		}

		return fmt.Errorf("Binding found but expected members is %v, got %v", members, roleMembers)
	}
}

func (suite testSuite) testAccGroupAddAccessBinding(groupID, role, userID string) error {
	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return configErr
	}

	client := organizationmanagersdk.NewGroupClient(config.SDK)

	ctx, cancel := context.WithTimeout(config.Context(), svc_organization_manager.YandexOrganizationManagerIAMGroupDefaultTimeout)
	defer cancel()
	op, err := client.UpdateAccessBindings(config.Context(), &access.UpdateAccessBindingsRequest{
		ResourceId: groupID,
		AccessBindingDeltas: []*access.AccessBindingDelta{
			{
				Action: access.AccessBindingAction_ADD,
				AccessBinding: &access.AccessBinding{
					RoleId: role,
					Subject: &access.Subject{
						Id:   userID,
						Type: "userAccount",
					},
				},
			},
		},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return err
	}
	return nil
}

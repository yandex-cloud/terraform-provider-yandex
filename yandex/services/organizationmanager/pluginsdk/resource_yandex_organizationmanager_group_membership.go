package pluginsdk

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/organizationmanager/v1"
	organizationmanagersdk "github.com/yandex-cloud/go-sdk/v2/services/organizationmanager/v1"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const YandexOrganizationManagerGroupMembershipDefaultTimeout = 1 * time.Minute
const maximumUpdateDeltas = 1000

func ResourceYandexOrganizationManagerGroupMembership() *schema.Resource {
	return &schema.Resource{
		Description:   "Allows members management of a single Yandex Cloud Organization Manager Group. For more information, see [the official documentation](https://yandex.cloud/docs/organization/manage-groups#add-member).\n\n~> Multiple `yandex_organizationmanager_group_iam_binding` resources with the same group id will produce inconsistent behavior!\n",
		CreateContext: resourceYandexOrganizationManagerGroupMembershipCreate,
		ReadContext:   resourceYandexOrganizationManagerGroupMembershipRead,
		UpdateContext: resourceYandexOrganizationManagerGroupMembershipUpdate,
		DeleteContext: resourceYandexOrganizationManagerGroupMembershipDelete,

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(YandexOrganizationManagerGroupMembershipDefaultTimeout),
			Read:   schema.DefaultTimeout(YandexOrganizationManagerGroupMembershipDefaultTimeout),
			Update: schema.DefaultTimeout(YandexOrganizationManagerGroupMembershipDefaultTimeout),
			Delete: schema.DefaultTimeout(YandexOrganizationManagerGroupMembershipDefaultTimeout),
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"group_id": {
				Type:        schema.TypeString,
				Description: "The Group to add/remove members to/from.",
				ForceNew:    true,
				Required:    true,
			},
			"members": {
				Type:        schema.TypeSet,
				Description: "A set of members of the Group. Each member is represented by an id.",
				Set:         schema.HashString,
				Required:    true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
		},
	}
}

// Min returns the smaller of x or y.
func Min(x, y int64) int64 {
	if x > y {
		return y
	}
	return x
}

func updateGroupMembers(context context.Context, groupID string, members *schema.Set, meta interface{}, action organizationmanager.MemberDelta_MemberAction) error {
	// Nothing to update.
	if members.Len() == 0 {
		return nil
	}

	config := meta.(*providerconfig.Config)
	client := organizationmanagersdk.NewGroupClient(config.SDK)

	memberDeltas := make([]*organizationmanager.MemberDelta, 0, Min(int64(members.Len()), maximumUpdateDeltas))
	for i, member := range members.List() {
		memberDeltas = append(memberDeltas, &organizationmanager.MemberDelta{
			Action:    action,
			SubjectId: member.(string),
		})
		// API will reject requests with more than 1000 deltas.
		if len(memberDeltas) == maximumUpdateDeltas || i+1 == members.Len() {
			req := organizationmanager.UpdateGroupMembersRequest{
				GroupId:      groupID,
				MemberDeltas: memberDeltas,
			}

			op, err := client.UpdateMembers(context, &req)
			if err != nil {
				return fmt.Errorf("Error while requesting API to create GroupMembership: %s", err)
			}

			// Nothing of value in UpdateGroupMembersMetadata.
			_ = op.Metadata()

			_, err = op.Wait(context)
			if err != nil {
				return fmt.Errorf("Error while waiting operation to create GroupMembership: %s", err)
			}

			memberDeltas = memberDeltas[:0]
		}
	}

	return nil
}

func resourceYandexOrganizationManagerGroupMembershipCreate(context context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	groupID := d.Get("group_id").(string)
	members := d.Get("members").(*schema.Set)
	err := updateGroupMembers(context, groupID, members, meta, organizationmanager.MemberDelta_ADD)
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId("group-membership/" + groupID)
	return nil
}

func resourceYandexOrganizationManagerGroupMembershipRead(context context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*providerconfig.Config)
	cloudMembers, err := GetGroupMembers(context, config, d.Get("group_id").(string))
	if err != nil {
		return diag.FromErr(err)
	}

	cloudMembersS := schema.NewSet(schema.HashString, nil)
	for _, member := range cloudMembers {
		cloudMembersS.Add(member.SubjectId)
	}
	currentMembers := d.Get("members").(*schema.Set)
	members := cloudMembersS.Intersection(currentMembers)
	return diag.FromErr(d.Set("members", members))
}

func resourceYandexOrganizationManagerGroupMembershipUpdate(context context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	oldM, newM := d.GetChange("members")
	oldS := oldM.(*schema.Set)
	newS := newM.(*schema.Set)

	groupID := d.Get("group_id").(string)

	// Remove the ones that have been deleted.
	removedS := oldS.Difference(newS)
	err := updateGroupMembers(context, groupID, removedS, meta, organizationmanager.MemberDelta_REMOVE)
	if err != nil {
		return diag.FromErr(err)
	}

	// Add the new ones.
	addedS := newS.Difference(oldS)
	return diag.FromErr(updateGroupMembers(context, groupID, addedS, meta, organizationmanager.MemberDelta_ADD))
}

func resourceYandexOrganizationManagerGroupMembershipDelete(context context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	groupID := d.Get("group_id").(string)
	members := d.Get("members").(*schema.Set)
	return diag.FromErr(updateGroupMembers(context, groupID, members, meta, organizationmanager.MemberDelta_REMOVE))
}

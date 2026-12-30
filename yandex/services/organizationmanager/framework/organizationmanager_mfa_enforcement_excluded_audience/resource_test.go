package organizationmanager_mfa_enforcement_excluded_audience_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	organizationmanager "github.com/yandex-cloud/go-genproto/yandex/cloud/organizationmanager/v1"
	organizationmanagersdk "github.com/yandex-cloud/go-sdk/v2/services/organizationmanager/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	test "github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMain(m *testing.M) {
	resource.TestMain(m)
}

func TestAccOrganizationManagerMfaEnforcementExcludedAudienceCreate(t *testing.T) {
	organizationId := test.GetExampleOrganizationID()
	suffix := acctest.RandString(10)
	subjectConfig := testAccMfaExcludedAudienceSubject(organizationId, suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: subjectConfig + testAccMfaEnforcement(organizationId) + testAccMfaEnforcementExcludedAudience("yandex_organizationmanager_idp_user.subject1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMfaEnforcementWithExcludedAudienceExists(t, "yandex_organizationmanager_mfa_enforcement.foo", "yandex_organizationmanager_mfa_enforcement_excluded_audience.bar"),
					resource.TestCheckResourceAttr("yandex_organizationmanager_mfa_enforcement.foo", "organization_id", organizationId),
					resource.TestCheckResourceAttrPair("yandex_organizationmanager_mfa_enforcement_excluded_audience.bar", "subject_id", "yandex_organizationmanager_idp_user.subject1", "user_id"),
				),
			},
		},
	})
}

func TestAccOrganizationManagerMfaEnforcementExcludedAudienceRecreateForNewSubjectId(t *testing.T) {
	organizationId := test.GetExampleOrganizationID()
	suffix := acctest.RandString(10)
	subjectsConfig := testAccMfaExcludedAudienceSubject(organizationId, suffix) + testAccMfaExcludedAudienceSecondSubject(suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: subjectsConfig + testAccMfaEnforcement(organizationId) + testAccMfaEnforcementExcludedAudience("yandex_organizationmanager_idp_user.subject1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMfaEnforcementWithExcludedAudienceExists(t, "yandex_organizationmanager_mfa_enforcement.foo", "yandex_organizationmanager_mfa_enforcement_excluded_audience.bar"),
					resource.TestCheckResourceAttrPair("yandex_organizationmanager_mfa_enforcement_excluded_audience.bar", "subject_id", "yandex_organizationmanager_idp_user.subject1", "user_id"),
				),
			},
			{
				Config: subjectsConfig + testAccMfaEnforcement(organizationId) + testAccMfaEnforcementExcludedAudience("yandex_organizationmanager_idp_user.subject2"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMfaEnforcementWithExcludedAudienceExists(t, "yandex_organizationmanager_mfa_enforcement.foo", "yandex_organizationmanager_mfa_enforcement_excluded_audience.bar"),
					resource.TestCheckResourceAttrPair("yandex_organizationmanager_mfa_enforcement_excluded_audience.bar", "subject_id", "yandex_organizationmanager_idp_user.subject2", "user_id"),
				),
			},
		},
	})
}

func TestAccOrganizationManagerMfaEnforcementExcludedAudienceDelete(t *testing.T) {
	organizationId := test.GetExampleOrganizationID()
	suffix := acctest.RandString(10)
	subjectConfig := testAccMfaExcludedAudienceSubject(organizationId, suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { test.AccPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             func(s *terraform.State) error { return testAccCheckDestroy(t, s) },
		Steps: []resource.TestStep{
			{
				Config: subjectConfig + testAccMfaEnforcement(organizationId) + testAccMfaEnforcementExcludedAudience("yandex_organizationmanager_idp_user.subject1"),
				Check:  testAccCheckMfaEnforcementWithExcludedAudienceExists(t, "yandex_organizationmanager_mfa_enforcement.foo", "yandex_organizationmanager_mfa_enforcement_excluded_audience.bar"),
			},
			{
				Config: subjectConfig + testAccMfaEnforcement(organizationId),
				Check:  testAccCheckMfaEnforcementWithExcludedAudienceExists(t, "yandex_organizationmanager_mfa_enforcement.foo"),
			},
		},
	})
}

func testAccMfaEnforcement(organizationId string) string {
	return fmt.Sprintf(`
resource "yandex_organizationmanager_mfa_enforcement" "foo" {
	name            = "test-mfa-enforcement-name"
	organization_id = "%s"
	acr_id 		    = "any-mfa"
	ttl 		    = "5m0s"
	status 		    = "MFA_ENFORCEMENT_STATUS_ACTIVE"
	enroll_window   = "5h"
}
`, organizationId)
}

func testAccMfaEnforcementExcludedAudience(subjectResource string) string {
	return fmt.Sprintf(`
resource "yandex_organizationmanager_mfa_enforcement_excluded_audience" "bar" {
	mfa_enforcement_id = yandex_organizationmanager_mfa_enforcement.foo.id
	subject_id = %s.user_id
}
`, subjectResource)
}

func testAccMfaExcludedAudienceSubject(organizationID, suffix string) string {
	return fmt.Sprintf(`
resource "yandex_organizationmanager_idp_userpool" "excluded_audience" {
  name              = "tf-acc-test-userpool-mfa-excluded-%[1]s"
  organization_id   = "%[2]s"
  default_subdomain = "tf-acc-mfa-excluded-%[1]s"
}

resource "yandex_organizationmanager_idp_user" "subject1" {
  userpool_id = yandex_organizationmanager_idp_userpool.excluded_audience.userpool_id
  username    = "subject1@tf-acc-mfa-excluded-%[1]s.idp.yandexcloud.net"
  full_name   = "MFA Excluded Subject One"
  email       = "excluded-subject1-%[1]s@example.com"
  is_active   = true
  password_spec = {
    password = "MfaTest195!-%[1]s"
  }
}
`, suffix, organizationID)
}

func testAccMfaExcludedAudienceSecondSubject(suffix string) string {
	return fmt.Sprintf(`
resource "yandex_organizationmanager_idp_user" "subject2" {
  userpool_id = yandex_organizationmanager_idp_userpool.excluded_audience.userpool_id
  username    = "subject2@tf-acc-mfa-excluded-%[1]s.idp.yandexcloud.net"
  full_name   = "MFA Excluded Subject Two"
  email       = "excluded-subject2-%[1]s@example.com"
  is_active   = true
  password_spec = {
    password = "MfaTest195!-%[1]s"
  }
}
`, suffix)
}

func testAccCheckMfaEnforcementWithExcludedAudienceExists(t *testing.T, mfaEnforcement string, audiences ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := test.ProviderConfig(t)
		client := organizationmanagersdk.NewMfaEnforcementClient(config.SDKv2)
		mfaEnforcementRS, err := resourceState(s, mfaEnforcement)
		if err != nil {
			return err
		}
		mfaEnforcementId := mfaEnforcementRS.Primary.ID
		resp1, err := client.Get(context.Background(), &organizationmanager.GetMfaEnforcementRequest{
			MfaEnforcementId: mfaEnforcementId,
		})
		if err != nil {
			return err
		}
		if resp1.Id != mfaEnforcementId {
			return fmt.Errorf("MFA enforcement %s not found", mfaEnforcement)
		}
		resp2, err := client.ListExcludedAudience(context.Background(), &organizationmanager.ListExcludedAudienceRequest{
			MfaEnforcementId: mfaEnforcementId,
		})
		if err != nil {
			return err
		}
		if len(audiences) != len(resp2.Subjects) {
			expected := ""
			for _, s := range resp2.Subjects {
				if expected != "" {
					expected += ", "
				}
				expected += s.Id
			}
			got := ""
			for _, audience := range audiences {
				audienceRS, err := resourceState(s, audience)
				if err != nil {
					return err
				}
				subjectId := audienceRS.Primary.Attributes["subject_id"]
				if got != "" {
					got += ", "
				}
				got += subjectId
			}
			return fmt.Errorf("invalid MFA enforcement's excluded audience: expected '%s', got '%s'", expected, got)
		}
		for _, audience := range audiences {
			audienceRS, err := resourceState(s, audience)
			if err != nil {
				return err
			}
			if audienceRS.Primary.Attributes["mfa_enforcement_id"] != mfaEnforcementId {
				return fmt.Errorf("invalid MFA enforcement id in excluded audience: expected '%s', got '%s'", mfaEnforcementId, audienceRS.Primary.Attributes["mfa_enforcement_id"])
			}
			subjectId := audienceRS.Primary.Attributes["subject_id"]
			found := false
			for _, s := range resp2.Subjects {
				if s.Id == subjectId {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("excluded audience '%s' for MFA enforcement '%s' not found", subjectId, mfaEnforcementId)
			}
		}
		return nil
	}
}

func resourceState(s *terraform.State, resourceName string) (*terraform.ResourceState, error) {
	rs, ok := s.RootModule().Resources[resourceName]
	if !ok {
		return nil, fmt.Errorf("resource '%s' not found", resourceName)
	}
	if rs.Primary.ID == "" {
		return nil, fmt.Errorf("no id is set for resource '%s'", resourceName)
	}
	return rs, nil
}

func testAccCheckDestroy(t *testing.T, s *terraform.State) error {
	config := test.ProviderConfig(t)
	var err error
	for _, rs := range s.RootModule().Resources {
		if rs.Type == "yandex_organizationmanager_mfa_enforcement" {
			_, err = organizationmanagersdk.NewMfaEnforcementClient(config.SDKv2).Get(context.Background(), &organizationmanager.GetMfaEnforcementRequest{
				MfaEnforcementId: rs.Primary.ID,
			})
		}
		if err != nil {
			if grpcStatus, ok := status.FromError(err); ok && grpcStatus != nil && grpcStatus.Code() == codes.NotFound {
				return nil
			} else if ok {
				return fmt.Errorf("error while requesting Yandex Cloud: grpc code error : %d, http message error: %s", grpcStatus.Code(), grpcStatus.Message())
			}
			return fmt.Errorf("MFA enforcement '%s' still exists", rs.Primary.ID)
		}
	}

	return nil
}

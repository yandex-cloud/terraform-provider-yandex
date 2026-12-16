package yandex_dns_firewall_iam_binding_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	dns "github.com/yandex-cloud/go-genproto/yandex/cloud/dns/v1"
	dnsv1sdk "github.com/yandex-cloud/go-sdk/v2/services/dns/v1"
	yandex_framework "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/testhelpers"
	iam "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testhelpers"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const (
	defaultTimeout = 5 * time.Minute

	dnsFirewallIAMBindingResourceType = "yandex_dns_firewall_iam_binding"
	dnsFirewallIAMBindingResourceFoo  = dnsFirewallIAMBindingResourceType + ".foo"
	dnsFirewallIAMBindingResourceBar  = dnsFirewallIAMBindingResourceType + ".bar"

	dnsFirewallIAMRoleUser   = "dns.firewallUser"
	dnsFirewallIAMRoleEditor = "dns.firewallEditor"
)

func TestAccDNSFirewallIamBinding_basic(t *testing.T) {
	var (
		firewall dns.DnsFirewall
		folderID = testhelpers.GetExampleFolderID()
		name     = fmt.Sprintf("tf-test-%s", acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum))
		ctx      = context.Background()
		role     = dnsFirewallIAMRoleUser
		userID   = "system:allAuthenticatedUsers"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testhelpers.AccPreCheck(t) },
		ProtoV6ProviderFactories: testhelpers.AccProviderFactories,
		CheckDestroy:             testAccCheckDnsFirewallDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDnsFirewallIamBindingConfig(folderID, name, role, userID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDnsFirewallExistsWithObj("yandex_dns_firewall.test", &firewall),
					iam.TestAccCheckIamBindingContainsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()
						return dnsv1sdk.NewDnsFirewallClient(cfg.SDKv2), nil
					}, &firewall, role, []string{userID}),
				),
			},
			iam.IAMBindingImportTestStep(dnsFirewallIAMBindingResourceFoo, &firewall, role, "dns_firewall_id"),
		},
	})
}

func TestAccDNSFirewallIamBinding_multiple(t *testing.T) {
	var (
		firewall dns.DnsFirewall
		folderID = testhelpers.GetExampleFolderID()
		name     = fmt.Sprintf("tf-test-%s", acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum))
		ctx      = context.Background()
		roleFoo  = dnsFirewallIAMRoleUser
		roleBar  = dnsFirewallIAMRoleEditor
		userID   = "system:allAuthenticatedUsers"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testhelpers.AccPreCheck(t) },
		ProtoV6ProviderFactories: testhelpers.AccProviderFactories,
		CheckDestroy:             testAccCheckDnsFirewallDestroy,
		Steps: []resource.TestStep{
			// Prepare firewall without bindings
			{
				Config: testAccDnsFirewallBasic(folderID, name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDnsFirewallExistsWithObj("yandex_dns_firewall.test", &firewall),
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()
						return dnsv1sdk.NewDnsFirewallClient(cfg.SDKv2), nil
					}, &firewall, roleFoo),
				),
			},
			// One binding
			{
				Config: testAccDnsFirewallIamBindingConfig(folderID, name, roleFoo, userID),
				Check: iam.TestAccCheckIamBindingContainsMembers(ctx, func() (iam.BindingsGetter, error) {
					cfg := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()
					return dnsv1sdk.NewDnsFirewallClient(cfg.SDKv2), nil
				}, &firewall, roleFoo, []string{userID}),
			},
			iam.IAMBindingImportTestStep(dnsFirewallIAMBindingResourceFoo, &firewall, roleFoo, "dns_firewall_id"),
			// Two bindings
			{
				Config: testAccDnsFirewallIamBindingMultipleConfig(folderID, name, roleFoo, roleBar, userID),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingContainsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()
						return dnsv1sdk.NewDnsFirewallClient(cfg.SDKv2), nil
					}, &firewall, roleFoo, []string{userID}),
					iam.TestAccCheckIamBindingContainsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()
						return dnsv1sdk.NewDnsFirewallClient(cfg.SDKv2), nil
					}, &firewall, roleBar, []string{userID}),
				),
			},
			iam.IAMBindingImportTestStep(dnsFirewallIAMBindingResourceFoo, &firewall, roleFoo, "dns_firewall_id"),
			iam.IAMBindingImportTestStep(dnsFirewallIAMBindingResourceBar, &firewall, roleBar, "dns_firewall_id"),
			// Remove all bindings
			{
				Config: testAccDnsFirewallBasic(folderID, name),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()
						return dnsv1sdk.NewDnsFirewallClient(cfg.SDKv2), nil
					}, &firewall, roleFoo),
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()
						return dnsv1sdk.NewDnsFirewallClient(cfg.SDKv2), nil
					}, &firewall, roleBar),
				),
			},
		},
	})
}

func testAccCheckDnsFirewallDestroy(s *terraform.State) error {
	config := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_dns_firewall" {
			continue
		}

		md := new(metadata.MD)
		_, err := dnsv1sdk.NewDnsFirewallClient(config.SDKv2).Get(
			context.Background(),
			&dns.GetDnsFirewallRequest{DnsFirewallId: rs.Primary.ID},
			grpc.Header(md),
		)

		if err == nil {
			return fmt.Errorf("DNS Firewall %s still exists", rs.Primary.ID)
		}
	}

	return nil
}

func testAccCheckDnsFirewallExistsWithObj(resourceName string, firewall *dns.DnsFirewall) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set for %s", resourceName)
		}

		config := testhelpers.AccProvider.(*yandex_framework.Provider).GetConfig()

		md := new(metadata.MD)
		found, err := dnsv1sdk.NewDnsFirewallClient(config.SDKv2).Get(
			context.Background(),
			&dns.GetDnsFirewallRequest{DnsFirewallId: rs.Primary.ID},
			grpc.Header(md),
		)
		if err != nil {
			return err
		}

		firewall.Id = found.Id
		return nil
	}
}

func testAccDnsFirewallBasic(folderID, name string) string {
	return fmt.Sprintf(`
resource "yandex_dns_firewall" "test" {
  folder_id = "%s"
  name      = "%s"
  enabled   = true
}
`, folderID, name)
}

func testAccDnsFirewallIamBindingConfig(folderID, name, role, userID string) string {
	return fmt.Sprintf(`
resource "yandex_dns_firewall" "test" {
  folder_id = "%s"
  name      = "%s"
  enabled   = true
}

resource "yandex_dns_firewall_iam_binding" "foo" {
  dns_firewall_id = yandex_dns_firewall.test.id
  role            = "%s"
  members         = ["%s"]
}
`, folderID, name, role, userID)
}

func testAccDnsFirewallIamBindingMultipleConfig(folderID, name, roleFoo, roleBar, userID string) string {
	return fmt.Sprintf(`
resource "yandex_dns_firewall" "test" {
  folder_id = "%s"
  name      = "%s"
  enabled   = true
}

resource "yandex_dns_firewall_iam_binding" "foo" {
  dns_firewall_id = yandex_dns_firewall.test.id
  role            = "%s"
  members         = ["%s"]
}

resource "yandex_dns_firewall_iam_binding" "bar" {
  dns_firewall_id = yandex_dns_firewall.test.id
  role            = "%s"
  members         = ["%s"]
}
`, folderID, name, roleFoo, userID, roleBar, userID)
}

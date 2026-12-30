package acceptance

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/dns/v1"
	dnssdk "github.com/yandex-cloud/go-sdk/v2/services/dns/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/vpc/testfixtures"
)

func TestAccDNSRecordSet_basic(t *testing.T) {
	t.Parallel()

	var rs dns.RecordSet
	zoneName := acctest.RandomWithPrefix("tf-dns-zone")
	fqdn := acctest.RandomWithPrefix("tf-test") + ".dnstest.test."

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: testfixtures.CheckAddressDestroy(acceptance.PluginSDKConfigFunc(t)),
		Steps: []resource.TestStep{
			{
				Config: testAccDNSRecordSetBasic(zoneName, fqdn),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDNSRecordSetExists(t, "yandex_dns_recordset.rs1", &rs),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "type", "A"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "name", "srv."+fqdn),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "ttl", "200"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "description", "rs1 description 1"),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.1", true),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.2", true),
				),
			},
			{
				ResourceName:      "yandex_dns_recordset.rs1",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDNSRecordSet_short(t *testing.T) {
	t.Parallel()

	var rs dns.RecordSet
	zoneName := acctest.RandomWithPrefix("tf-dns-zone")
	fqdn := acctest.RandomWithPrefix("tf-test") + ".dnstest.test."

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: testfixtures.CheckAddressDestroy(acceptance.PluginSDKConfigFunc(t)),
		Steps: []resource.TestStep{
			{
				Config: testAccDNSRecordSetBasicShort(zoneName, fqdn),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDNSRecordSetExists(t, "yandex_dns_recordset.rs1", &rs),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "type", "A"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "name", "srv"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "ttl", "200"),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.1", true),
				),
			},
			{
				ResourceName:      "yandex_dns_recordset.rs1",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDNSRecordSet_zoneChange(t *testing.T) {
	t.Parallel()

	var rs dns.RecordSet
	zoneName := acctest.RandomWithPrefix("tf-dns-zone")
	fqdn := acctest.RandomWithPrefix("tf-test") + ".dnstest.test."

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: testfixtures.CheckAddressDestroy(acceptance.PluginSDKConfigFunc(t)),
		Steps: []resource.TestStep{
			{
				Config: testAccDNSRecordSetBasic(zoneName, fqdn),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDNSRecordSetExists(t, "yandex_dns_recordset.rs1", &rs),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "type", "A"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "name", "srv."+fqdn),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "ttl", "200"),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.1", true),
				),
			}, {
				Config: testAccDNSRecordSetBasic2(zoneName, fqdn),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDNSRecordSetExists(t, "yandex_dns_recordset.rs1", &rs),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "type", "A"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "name", "srv2."+fqdn),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "ttl", "200"),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.1", true),
				),
			},
			{
				ResourceName:      "yandex_dns_recordset.rs1",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDNSRecordSet_update(t *testing.T) {
	t.Parallel()

	var rs dns.RecordSet
	zoneName := acctest.RandomWithPrefix("tf-dns-zone")
	fqdn := acctest.RandomWithPrefix("tf-test") + ".dnstest.test."

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: testfixtures.CheckAddressDestroy(acceptance.PluginSDKConfigFunc(t)),
		Steps: []resource.TestStep{
			{
				Config: testAccDNSRecordSetBasic(zoneName, fqdn),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDNSRecordSetExists(t, "yandex_dns_recordset.rs1", &rs),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "type", "A"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "name", "srv."+fqdn),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "ttl", "200"),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.1", true),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.2", true),
				),
			},
			{
				Config: testAccDNSRecordSetBasic4(zoneName, fqdn),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDNSRecordSetExists(t, "yandex_dns_recordset.rs1", &rs),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "type", "A"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "name", "srv."+fqdn),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "description", "rs1 description 2"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "ttl", "200"),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.1", false),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.2", false),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.3", true),
				),
			},
			{
				Config: testAccDNSRecordSetBasic3(zoneName, fqdn),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDNSRecordSetExists(t, "yandex_dns_recordset.rs1", &rs),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "type", "CNAME"),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "name", "srv2."+fqdn),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "description", ""),
					resource.TestCheckResourceAttr("yandex_dns_recordset.rs1", "ttl", "300"),
					testAccCheckDnsRecordsetData(&rs, "srv."+fqdn, true),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.1", false),
					testAccCheckDnsRecordsetData(&rs, "192.168.0.2", false),
				),
			},
			{
				ResourceName: "yandex_dns_recordset.rs1",
				ImportState:  true,
			},
		},
	})
}

func testAccCheckDNSRecordSetExists(t *testing.T, name string, rst *dns.RecordSet) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		dnsZoneId := rs.Primary.Attributes["zone_id"]
		dnsName := rs.Primary.Attributes["name"]
		dnsType := rs.Primary.Attributes["type"]

		providerConfig, configErr := acceptance.PluginSDKConfig(t)
		if configErr != nil {
			return configErr
		}
		client := dnssdk.NewDnsZoneClient(providerConfig.SDK)

		found, err := client.GetRecordSet(context.Background(), &dns.GetDnsZoneRecordSetRequest{
			DnsZoneId: dnsZoneId,
			Name:      dnsName,
			Type:      dnsType,
		})
		if err != nil {
			return err
		}

		//goland:noinspection GoVetCopyLock
		*rst = *found

		return nil
	}
}

func testAccCheckDnsRecordsetData(rs *dns.RecordSet, data string, isPresent bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		var found bool
		for _, s := range rs.Data {
			if s == data {
				found = true
				break
			}
		}

		if found != isPresent {
			return fmt.Errorf("invalid presence for data %s in record set %s %s", data, rs.Type, rs.Name)
		}

		return nil
	}
}

func testAccDNSRecordSetBasic(name, fqdn string) string {
	return fmt.Sprintf(`
resource "yandex_dns_zone" "zone1" {
  name        = "%[1]s"
  description = "desc"
  zone        = "%[2]s"
}

resource "yandex_dns_recordset" "rs1" {
  zone_id     = yandex_dns_zone.zone1.id
  name        = "srv.%[2]s"
  type        = "A"
  description = "rs1 description 1"
  ttl         = 200
  data        = ["192.168.0.1", "192.168.0.2"]
}
`, name, fqdn)
}

func testAccDNSRecordSetBasicShort(name, fqdn string) string {
	return fmt.Sprintf(`
resource "yandex_dns_zone" "zone1" {
  name        = "%[1]s"
  description = "desc"
  zone        = "%[2]s"
}

resource "yandex_dns_recordset" "rs1" {
  zone_id = yandex_dns_zone.zone1.id
  name    = "srv"
  type    = "A"
  ttl     = 200
  data    = ["192.168.0.1"]
}
`, name, fqdn)
}

func testAccDNSRecordSetBasic2(name, fqdn string) string {
	return fmt.Sprintf(`
resource "yandex_dns_zone" "zone1" {
  name        = "%[1]s"
  description = "desc"
  zone        = "%[2]s"
}

resource "yandex_dns_recordset" "rs1" {
  zone_id = yandex_dns_zone.zone1.id
  name    = "srv2.%[2]s"
  type    = "A"
  ttl     = 200
  data    = ["192.168.0.1", "192.168.0.2"]
}
`, name, fqdn)
}

func testAccDNSRecordSetBasic3(name, fqdn string) string {
	return fmt.Sprintf(`
resource "yandex_dns_zone" "zone1" {
  name        = "%[1]s"
  description = "desc"
  zone        = "%[2]s"
}

resource "yandex_dns_recordset" "rs1" {
  zone_id = yandex_dns_zone.zone1.id
  name    = "srv2.%[2]s"
  type    = "CNAME"
  ttl     = 300
  data    = ["srv.%[2]s"]
}
`, name, fqdn)
}

func testAccDNSRecordSetBasic4(name, fqdn string) string {
	return fmt.Sprintf(`
resource "yandex_dns_zone" "zone1" {
  name        = "%[1]s"
  description = "desc"
  zone        = "%[2]s"
}

resource "yandex_dns_recordset" "rs1" {
  zone_id     = yandex_dns_zone.zone1.id
  name        = "srv.%[2]s"
  type        = "A"
  description = "rs1 description 2"
  ttl         = 200
  data        = ["192.168.0.3"]
}

resource "yandex_dns_recordset" "rs2" {
  zone_id     = yandex_dns_zone.zone1.id
  name        = "srv3"
  type        = "A"
  description = "rs2 description 1"
  ttl         = 200
  data        = ["192.168.0.10"]
}
`, name, fqdn)
}

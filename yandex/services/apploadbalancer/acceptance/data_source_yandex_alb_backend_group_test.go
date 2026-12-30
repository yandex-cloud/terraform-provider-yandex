package acceptance

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/apploadbalancer/v1"
	albsdk "github.com/yandex-cloud/go-sdk/v2/services/apploadbalancer/v1"
)

const albBgDataSourceResource = "data.yandex_alb_backend_group.test-bg-ds"

func TestAccDataSourceALBBackendGroup_byID(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	bgName := acctest.RandomWithPrefix("tf-bg")
	bgDesc := "tf-bg-description"
	folderID := acceptance.FolderID()

	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceALBBackendGroupConfigByID(bgName, bgDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					statecheck.CheckResourceIDField(albBgDataSourceResource, "backend_group_id"),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "name", bgName),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "description", bgDesc),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "folder_id", folderID),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "target.#", "0"),
					statecheck.CheckCreatedAtAttr(albBgDataSourceResource),
					testAccCheckALBBackendGroupValues(&bg, false, false, false),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_byName(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	bgName := acctest.RandomWithPrefix("tf-bg")
	bgDesc := "tf-bg-description"
	folderID := acceptance.FolderID()

	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceALBBackendGroupConfigByName(bgName, bgDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					statecheck.CheckResourceIDField(albBgDataSourceResource, "backend_group_id"),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "name", bgName),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "description", bgDesc),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "folder_id", folderID),
					resource.TestCheckResourceAttr(albBgDataSourceResource, "target.#", "0"),
					statecheck.CheckCreatedAtAttr(albBgDataSourceResource),
					testAccCheckALBBackendGroupValues(&bg, false, false, false),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_fullWithHTTPBackend(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsDataSource = true
	BGResource.IsHTTPBackend = true

	backendPath := ""
	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.ExistsFirstElementWithAttr(
						albBgDataSourceResource, "http_backend", "tls", &backendPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "tls.0.sni", func(value string) error {
							tlsSni := bg.GetHttp().GetBackends()[0].Tls.Sni
							if value != tlsSni {
								return fmt.Errorf("BackendGroup's http backend's tls sni doesnt't match. %s != %s", value, tlsSni)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.locality_aware_routing_percent", func(value string) error {
							lbConfigPercent := bg.GetHttp().GetBackends()[0].LoadBalancingConfig.LocalityAwareRoutingPercent
							if value != strconv.FormatInt(lbConfigPercent, 10) {
								return fmt.Errorf("BackendGroup's http backend's load balancing config locality aware routing percent doesnt't match. %s != %d", value, lbConfigPercent)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.panic_threshold", func(value string) error {
							lbConfigPanicThreshold := bg.GetHttp().GetBackends()[0].LoadBalancingConfig.PanicThreshold
							if value != strconv.FormatInt(lbConfigPanicThreshold, 10) {
								return fmt.Errorf("BackendGroup's http backend's load balancing config panic threshold doesnt't match. %s != %d", value, lbConfigPanicThreshold)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.strict_locality", func(value string) error {
							lbConfigStrictLocality := bg.GetHttp().GetBackends()[0].LoadBalancingConfig.StrictLocality
							if value != strconv.FormatBool(lbConfigStrictLocality) {
								return fmt.Errorf("BackendGroup's http backend's load balancing config panic threshold doesnt't match. %s != %t", value, lbConfigStrictLocality)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_withClientCertificate(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsDataSource = true
	BGResource.IsHTTPBackend = true
	BGResource.IsUseClientCertificate = true
	BGResource.ClientCertificateID = os.Getenv("ALB_TEST_CLIENT_CERTIFICATE_ID")

	backendPath := ""
	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.ExistsFirstElementWithAttr(
						albBgDataSourceResource, "http_backend", "tls", &backendPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "tls.0.sni", func(value string) error {
							backends := bg.GetHttp().GetBackends()
							if len(backends) == 0 {
								return fmt.Errorf("BackendGroup's http backend doesn't exist")
							}
							tlsSni := backends[0].GetTls().GetSni()
							if value != tlsSni {
								return fmt.Errorf("BackendGroup's http backend's tls sni doesn't match. %s != %s", value, tlsSni)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "tls.0.client_certificate.0.certificate_id", func(value string) error {
							backends := bg.GetHttp().GetBackends()
							if len(backends) == 0 {
								return fmt.Errorf("BackendGroup's http backend doesn't exist")
							}
							certID := backends[0].GetTls().GetClientCertificate().GetCertificateId()
							if value != certID {
								return fmt.Errorf("BackendGroup's http backend's tls client certificate id doesn't match. %s != %s", value, certID)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_fullWithHTTPBackendForStorageBucket(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsDataSource = true
	BGResource.IsHTTPBackend = true
	BGResource.IsStorageBackend = true
	BGResource.StorageBackendBucket = "test-tf-bucket"

	backendPath := ""
	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.ExistsFirstElementWithAttr(
						albBgDataSourceResource, "http_backend", "tls", &backendPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "tls.0.sni", func(value string) error {
							tlsSni := bg.GetHttp().GetBackends()[0].Tls.Sni
							if value != tlsSni {
								return fmt.Errorf("BackendGroup's http backend's tls sni doesnt't match. %s != %s", value, tlsSni)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "storage_bucket", func(value string) error {
							bucket := bg.GetHttp().GetBackends()[0].GetStorageBucket().GetBucket()
							if value != bucket {
								return fmt.Errorf("BackendGroup's http backend's storage bucket doesnt't match. %s != %s", value, bucket)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_withSessionAffinityHeader(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsDataSource = true
	BGResource.IsHTTPBackend = true
	BGResource.UseHeaderAffinity = true

	affinityPath := "session_affinity"
	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &affinityPath, "0.header.0.header_name", func(value string) error {
							hdrName := bg.GetHttp().GetHeader().GetHeaderName()
							if value != hdrName {
								return fmt.Errorf("BackendGroup's http backend's header affinity doesnt't match. %s != %s", value, hdrName)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_withSessionAffinityCookie(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsDataSource = true
	BGResource.IsHTTPBackend = true
	BGResource.UseCookieAffinity = true

	affinityPath := "session_affinity"
	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &affinityPath, "0.cookie.0.name", func(value string) error {
							cookieName := bg.GetHttp().GetCookie().GetName()
							if value != cookieName {
								return fmt.Errorf("BackendGroup's http backend's cookie affinity doesnt't match. %s != %s", value, cookieName)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &affinityPath, "0.cookie.0.path", func(value string) error {
							cookiePath := bg.GetHttp().GetCookie().GetPath()
							if value != cookiePath {
								return fmt.Errorf("BackendGroup's http backend's cookie affinity path doesnt't match. %s != %s", value, cookiePath)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_fullWithStreamBackend(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsDataSource = true
	BGResource.IsStreamBackend = true

	backendPath := ""
	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, false, true),
					statecheck.ExistsFirstElementWithAttr(
						albBgDataSourceResource, "stream_backend", "tls", &backendPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "tls.0.sni", func(value string) error {
							tlsSni := bg.GetStream().GetBackends()[0].Tls.Sni
							if value != tlsSni {
								return fmt.Errorf("BackendGroup's Stream backend's tls sni doesnt't match. %s != %s", value, tlsSni)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.locality_aware_routing_percent", func(value string) error {
							lbConfigPercent := bg.GetStream().GetBackends()[0].LoadBalancingConfig.LocalityAwareRoutingPercent
							if value != strconv.FormatInt(lbConfigPercent, 10) {
								return fmt.Errorf("BackendGroup's Stream backend's load balancing config locality aware routing percent doesnt't match. %s != %d", value, lbConfigPercent)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.panic_threshold", func(value string) error {
							lbConfigPanicThreshold := bg.GetStream().GetBackends()[0].LoadBalancingConfig.PanicThreshold
							if value != strconv.FormatInt(lbConfigPanicThreshold, 10) {
								return fmt.Errorf("BackendGroup's Stream backend's load balancing config panic threshold doesnt't match. %s != %d", value, lbConfigPanicThreshold)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.strict_locality", func(value string) error {
							lbConfigStrictLocality := bg.GetStream().GetBackends()[0].LoadBalancingConfig.StrictLocality
							if value != strconv.FormatBool(lbConfigStrictLocality) {
								return fmt.Errorf("BackendGroup's Stream backend's load balancing config panic threshold doesnt't match. %s != %t", value, lbConfigStrictLocality)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBBackendGroup_fullWithGrpcBackend(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsDataSource = true
	BGResource.IsGRPCBackend = true

	backendPath := ""
	var bg apploadbalancer.BackendGroup

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBBackendGroupExists(albBgDataSourceResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, true, false),
					statecheck.ExistsFirstElementWithAttr(
						albBgDataSourceResource, "grpc_backend", "tls", &backendPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "tls.0.sni", func(value string) error {
							tlsSni := bg.GetGrpc().GetBackends()[0].Tls.Sni
							if value != tlsSni {
								return fmt.Errorf("BackendGroup's grpc backend's tls sni doesnt't match. %s != %s", value, tlsSni)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.locality_aware_routing_percent", func(value string) error {
							lbConfigPercent := bg.GetGrpc().GetBackends()[0].LoadBalancingConfig.LocalityAwareRoutingPercent
							if value != strconv.FormatInt(lbConfigPercent, 10) {
								return fmt.Errorf("BackendGroup's grpc backend's load balancing config locality aware routing percent doesnt't match. %s != %d", value, lbConfigPercent)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.panic_threshold", func(value string) error {
							lbConfigPanicThreshold := bg.GetGrpc().GetBackends()[0].LoadBalancingConfig.PanicThreshold
							if value != strconv.FormatInt(lbConfigPanicThreshold, 10) {
								return fmt.Errorf("BackendGroup's Grpc backend's load balancing config panic threshold doesnt't match. %s != %d", value, lbConfigPanicThreshold)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albBgDataSourceResource, &backendPath, "load_balancing_config.0.strict_locality", func(value string) error {
							lbConfigStrictLocality := bg.GetGrpc().GetBackends()[0].LoadBalancingConfig.StrictLocality
							if value != strconv.FormatBool(lbConfigStrictLocality) {
								return fmt.Errorf("BackendGroup's grpc backend's load balancing config panic threshold doesnt't match. %s != %t", value, lbConfigStrictLocality)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func (suite testSuite) testAccDataSourceALBBackendGroupExists(bgName string, bg *apploadbalancer.BackendGroup) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[bgName]
		if !ok {
			return fmt.Errorf("Not found: %s", bgName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		client := albsdk.NewBackendGroupClient(config.SDK)

		found, err := client.Get(context.Background(), &apploadbalancer.GetBackendGroupRequest{
			BackendGroupId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("Backend Group not found")
		}

		*bg = *found

		return nil
	}
}

func testAccDataSourceALBBackendGroupConfigByID(name, desc string) string {
	return fmt.Sprintf(`
data "yandex_alb_backend_group" "test-bg-ds" {
  backend_group_id = "${yandex_alb_backend_group.test-bg.id}"
}

resource "yandex_alb_backend_group" "test-bg" {
  name			= "%s"
  description	= "%s"
}
`, name, desc)
}

func testAccDataSourceALBBackendGroupConfigByName(name, desc string) string {
	return fmt.Sprintf(`
data "yandex_alb_backend_group" "test-bg-ds" {
  name = "${yandex_alb_backend_group.test-bg.name}"
}

resource "yandex_alb_backend_group" "test-bg" {
  name			= "%s"
  description	= "%s"
}
`, name, desc)
}

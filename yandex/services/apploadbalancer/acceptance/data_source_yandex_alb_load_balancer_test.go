package acceptance

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/apploadbalancer/v1"
	albsdk "github.com/yandex-cloud/go-sdk/v2/services/apploadbalancer/v1"
	svc_alb "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/apploadbalancer/pluginsdk"
)

const albLoadBalancerDataSourceResource = "data.yandex_alb_load_balancer.test-alb-ds"

func TestAccDataSourceALBLoadBalancer_byID(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albName := acctest.RandomWithPrefix("tf-alb")
	albDesc := "Description for test"
	folderID := acceptance.FolderID()

	var loadBalancer apploadbalancer.LoadBalancer

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceALBLoadBalancerConfigByID(albName, albDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBLoadBalancerExists(albLoadBalancerDataSourceResource, &loadBalancer),
					statecheck.CheckResourceIDField(albLoadBalancerDataSourceResource, "load_balancer_id"),
					resource.TestCheckResourceAttr(albLoadBalancerDataSourceResource, "name", albName),
					resource.TestCheckResourceAttr(albLoadBalancerDataSourceResource, "description", albDesc),
					resource.TestCheckResourceAttr(albLoadBalancerDataSourceResource, "folder_id", folderID),
					statecheck.CheckCreatedAtAttr(albLoadBalancerDataSourceResource),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_byName(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albName := acctest.RandomWithPrefix("tf-alb")
	albDesc := "Description for test"
	folderID := acceptance.FolderID()

	var loadBalancer apploadbalancer.LoadBalancer

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceALBLoadBalancerConfigByName(albName, albDesc),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBLoadBalancerExists(albLoadBalancerDataSourceResource, &loadBalancer),
					statecheck.CheckResourceIDField(albLoadBalancerDataSourceResource, "load_balancer_id"),
					resource.TestCheckResourceAttr(albLoadBalancerDataSourceResource, "name", albName),
					resource.TestCheckResourceAttr(albLoadBalancerDataSourceResource, "description", albDesc),
					resource.TestCheckResourceAttr(albLoadBalancerDataSourceResource, "folder_id", folderID),
					statecheck.CheckCreatedAtAttr(albLoadBalancerDataSourceResource),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_streamListener(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsStreamListener = true
	albResource.IsStreamHandler = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "stream.0.handler.0.backend_group", &listenerPath,
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "stream.0.handler.0.idle_timeout", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "stream.0.handler.0.idle_timeout", func(value string) error {
							idleTimeout := alb.GetListeners()[0].GetStream().GetHandler().GetIdleTimeout()
							if realValue, _ := time.ParseDuration(value); realValue != idleTimeout.AsDuration() {
								return fmt.Errorf("ALB Load Balancer's listener's stream handler idle timeout doesnt't match. %v != %v", realValue, idleTimeout)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_httpListenerWithHTTP2Options(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsHTTPListener = true
	albResource.IsHTTPHandler = true
	albResource.IsHTTP2Options = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "http.0.handler.0.http2_options.0.max_concurrent_streams", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "http.0.handler.0.http2_options.0.max_concurrent_streams", func(value string) error {
							streams := alb.GetListeners()[0].GetHttp().GetHandler().GetHttp2Options().GetMaxConcurrentStreams()
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != streams {
								return fmt.Errorf("ALB Load Balancer's HTTP listener's max concurrent streams doesnt't match. %d != %d", realValue, streams)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_httpListenerWithAllowHTTP10(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsHTTPListener = true
	albResource.IsHTTPHandler = true
	albResource.IsAllowHTTP10 = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "http.0.handler.0.allow_http10", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "http.0.handler.0.allow_http10", func(value string) error {
							allowHTTP1 := alb.GetListeners()[0].GetHttp().GetHandler().GetAllowHttp10()
							if realValue, _ := strconv.ParseBool(value); realValue != allowHTTP1 {
								return fmt.Errorf("ALB Load Balancer's HTTP listener's allow HTTP 1.0 doesnt't match. %t != %t", realValue, allowHTTP1)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_httpListenerWithRewriteRequestID(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsHTTPListener = true
	albResource.IsHTTPHandler = true
	albResource.IsRewriteRequestID = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "http.0.handler.0.rewrite_request_id", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "http.0.handler.0.rewrite_request_id", func(value string) error {
							rewriteRequestID := alb.GetListeners()[0].GetHttp().GetHandler().GetRewriteRequestId()
							if realValue, _ := strconv.ParseBool(value); realValue != rewriteRequestID {
								return fmt.Errorf("ALB Load Balancer's HTTP listener's rewrite request id doesnt't match. %t != %t", realValue, rewriteRequestID)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_httpListenerWithRedirects(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsHTTPListener = true
	albResource.IsRedirects = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.TestExistsElementWithAttrValue(
						albLoadBalancerDataSourceResource, "listener", "http.0.redirects.0.http_to_https", albDefaultHTTPToHTTPS, &listenerPath,
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_tlsListenerWithStreamHandler(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsTLSListener = true
	albResource.IsStreamHandler = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "tls.0.default_handler.0.stream_handler.0.backend_group", &listenerPath,
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "tls.0.default_handler.0.stream_handler.0.idle_timeout", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.stream_handler.0.idle_timeout", func(value string) error {
							idleTimeout := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetStreamHandler().GetIdleTimeout()
							if realValue, _ := time.ParseDuration(value); realValue != idleTimeout.AsDuration() {
								return fmt.Errorf("ALB Load Balancer's listener's TLS stream handler idle timeout doesnt't match. %v != %v", realValue, idleTimeout)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_tlsListenerWithHTTP2Options(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsTLSListener = true
	albResource.IsHTTPHandler = true
	albResource.IsHTTP2Options = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "tls.0.default_handler.0.http_handler.0.http2_options.0.max_concurrent_streams", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.http_handler.0.http2_options.0.max_concurrent_streams", func(value string) error {
							streams := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetHttpHandler().GetHttp2Options().GetMaxConcurrentStreams()
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != streams {
								return fmt.Errorf("ALB Load Balancer's TLS listener's max concurrent streams doesnt't match. %d != %d", realValue, streams)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_tlsListenerWithAllowHTTP10(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsTLSListener = true
	albResource.IsHTTPHandler = true
	albResource.IsAllowHTTP10 = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "tls.0.default_handler.0.http_handler.0.allow_http10", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.http_handler.0.allow_http10", func(value string) error {
							allowHTTP1 := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetHttpHandler().GetAllowHttp10()
							if realValue, _ := strconv.ParseBool(value); realValue != allowHTTP1 {
								return fmt.Errorf("ALB Load Balancer's TLS listener's allow HTTP 1.0 doesnt't match. %t != %t", realValue, allowHTTP1)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_tlsListenerRewriteRequestID(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsTLSListener = true
	albResource.IsHTTPHandler = true
	albResource.IsRewriteRequestID = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "tls.0.default_handler.0.http_handler.0.rewrite_request_id", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.http_handler.0.rewrite_request_id", func(value string) error {
							rewriteRequestID := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetHttpHandler().GetRewriteRequestId()
							if realValue, _ := strconv.ParseBool(value); realValue != rewriteRequestID {
								return fmt.Errorf("ALB Load Balancer's TLS listener's rewrite request id doesnt't match. %t != %t", realValue, rewriteRequestID)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_httpListenerWithPreserveHTTP1HeaderCasing(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsHTTPListener = true
	albResource.IsHTTPHandler = true
	albResource.IsPreserveHTTP1HeaderCasing = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "http.0.handler.0.preserve_http1_header_casing", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "http.0.handler.0.preserve_http1_header_casing", func(value string) error {
							preserveHTTP1HeaderCasing := alb.GetListeners()[0].GetHttp().GetHandler().GetPreserveHttp1HeaderCasing()
							if realValue, _ := strconv.ParseBool(value); realValue != preserveHTTP1HeaderCasing {
								return fmt.Errorf("ALB Load Balancer's HTTP listener's preserve HTTP/1 header casing doesnt't match. %t != %t", realValue, preserveHTTP1HeaderCasing)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_tlsListenerWithPreserveHTTP1HeaderCasing(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsTLSListener = true
	albResource.IsHTTPHandler = true
	albResource.IsPreserveHTTP1HeaderCasing = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							albName := alb.GetListeners()[0].GetName()
							if value != albName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesnt't match. %s != %s", value, albName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "endpoint.0.ports.0", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "endpoint.0.ports.0", func(value string) error {
							port := alb.GetListeners()[0].GetEndpoints()[0].GetPorts()[0]
							if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != port {
								return fmt.Errorf("ALB Load Balancer's listener's endpoint's port doesnt't match. %d != %d", realValue, port)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "tls.0.default_handler.0.http_handler.0.preserve_http1_header_casing", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.http_handler.0.preserve_http1_header_casing", func(value string) error {
							preserveHTTP1HeaderCasing := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetHttpHandler().GetPreserveHttp1HeaderCasing()
							if realValue, _ := strconv.ParseBool(value); realValue != preserveHTTP1HeaderCasing {
								return fmt.Errorf("ALB Load Balancer's TLS listener's preserve HTTP/1 header casing doesnt't match. %t != %t", realValue, preserveHTTP1HeaderCasing)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func TestAccDataSourceALBLoadBalancer_logOptions(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	albResource := albLoadBalancerInfo()
	albResource.IsLogOptions = true
	albResource.IsDataSource = true
	albResource.AutoScalePolicy = true

	var alb apploadbalancer.LoadBalancer
	var rulesPath string

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "log_options", "discard_rule.0.http_codes.2", &rulesPath,
					),
					statecheck.CheckResourceSubAttrFn(albLoadBalancerDataSourceResource, &rulesPath, "discard_rule.0.http_codes.2", func(value string) error {
						httpCode := alb.GetLogOptions().GetDiscardRules()[0].GetHttpCodes()[2]
						if realValue, _ := strconv.ParseInt(value, 10, 64); realValue != httpCode {
							return fmt.Errorf("ALB Load Balancer's log options discard rule http code doesn't match. %d != %d", realValue, httpCode)
						}
						return nil
					}),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "log_options", "discard_rule.0.http_code_intervals.0", &rulesPath,
					),
					statecheck.CheckResourceSubAttrFn(albLoadBalancerDataSourceResource, &rulesPath, "discard_rule.0.http_code_intervals.0", func(value string) error {
						interval := alb.GetLogOptions().GetDiscardRules()[0].GetHttpCodeIntervals()[0]
						realValue, _ := svc_alb.ParseAlbHttpCodeInterval(value)
						if interval != realValue {
							return fmt.Errorf("ALB Load Balancer's log options discard rule http code interval doesn't match. %v != %v", realValue, interval)
						}
						return nil
					}),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "log_options", "discard_rule.0.grpc_codes.0", &rulesPath,
					),
					statecheck.CheckResourceSubAttrFn(albLoadBalancerDataSourceResource, &rulesPath, "discard_rule.0.grpc_codes.0", func(value string) error {
						grpcCode := alb.GetLogOptions().GetDiscardRules()[0].GetGrpcCodes()[0]
						realValue, _ := svc_alb.ParseCodeCode(value)
						if realValue != grpcCode {
							return fmt.Errorf("ALB Load Balancer's log options discard rule grpc code doesn't match. %v != %v", realValue, grpcCode)
						}
						return nil
					}),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "log_options", "disable", &rulesPath,
					),
					statecheck.CheckResourceSubAttrFn(albLoadBalancerDataSourceResource, &rulesPath, "disable", func(value string) error {
						disable := alb.GetLogOptions().GetDisable()
						realValue, _ := strconv.ParseBool(value)
						if realValue != disable {
							return fmt.Errorf("ALB Load Balancer's log options disable field doesn't match. %t != %t", realValue, disable)
						}
						return nil
					}),
				),
			},
			albLoadBalancerImportStep(),
		},
	})
}

func (suite testSuite) testAccDataSourceALBLoadBalancerExists(n string, loadBalancer *apploadbalancer.LoadBalancer) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ds, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if ds.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		client := albsdk.NewLoadBalancerClient(config.SDK)

		found, err := client.Get(context.Background(), &apploadbalancer.GetLoadBalancerRequest{
			LoadBalancerId: ds.Primary.ID,
		})

		if err != nil {
			return err
		}

		if found.Id != ds.Primary.ID {
			return fmt.Errorf("ALB Load Balancer not found")
		}

		*loadBalancer = *found

		return nil
	}
}

func testAccDataSourceALBLoadBalancerConfigByID(name, desc string) string {
	return fmt.Sprintf(`
data "yandex_alb_load_balancer" "test-alb-ds" {
  load_balancer_id = "${yandex_alb_load_balancer.test-alb.id}"
}

resource "yandex_alb_load_balancer" "test-alb" {
  name        = "%s"
  description = "%s"

  network_id = yandex_vpc_network.test-network.id

  security_group_ids = [yandex_vpc_security_group.test-security-group.id]

  labels = {
    tf-label    = "tf-label-value"
    empty-label = ""
  }

  allocation_policy {
    location {
      zone_id   = "ru-central1-a"
      subnet_id = yandex_vpc_subnet.test-subnet.id
    }
  }
}

resource "yandex_vpc_network" "test-network" {}

resource "yandex_vpc_subnet" "test-subnet" {
  zone           = "ru-central1-a"
  network_id     = yandex_vpc_network.test-network.id
  v4_cidr_blocks = ["192.168.0.0/24"]
}

resource "yandex_vpc_security_group" "test-security-group" {
  network_id = yandex_vpc_network.test-network.id

  ingress {
    protocol       = "TCP"
    description    = "healthchecks"
    port           = 30080
    v4_cidr_blocks = ["198.18.235.0/24", "198.18.248.0/24"]
  }
}
`, name, desc)
}

func testAccDataSourceALBLoadBalancerConfigByName(name, desc string) string {
	return fmt.Sprintf(`
data "yandex_alb_load_balancer" "test-alb-ds" {
  name = "${yandex_alb_load_balancer.test-alb.name}"
}

resource "yandex_alb_load_balancer" "test-alb" {
  name        = "%s"
  description = "%s"

  network_id = yandex_vpc_network.test-network.id

  security_group_ids = [yandex_vpc_security_group.test-security-group.id]

  labels = {
    tf-label    = "tf-label-value"
    empty-label = ""
  }

  allocation_policy {
    location {
      zone_id   = "ru-central1-a"
      subnet_id = yandex_vpc_subnet.test-subnet.id
    }
  }

  auto_scale_policy {
  	min_zone_size = 2
    max_size = 2
  }
}

resource "yandex_vpc_network" "test-network" {}

resource "yandex_vpc_subnet" "test-subnet" {
  zone           = "ru-central1-a"
  network_id     = yandex_vpc_network.test-network.id
  v4_cidr_blocks = ["192.168.0.0/24"]
}

resource "yandex_vpc_security_group" "test-security-group" {
  network_id = yandex_vpc_network.test-network.id

  ingress {
    protocol       = "TCP"
    description    = "healthchecks"
    port           = 30080
    v4_cidr_blocks = ["198.18.235.0/24", "198.18.248.0/24"]
  }
}
`, name, desc)
}

func TestAccDataSourceALBLoadBalancer_tlsListenerWithClientCertificatesVerification(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	albResource := albLoadBalancerInfo()
	albResource.IsTLSListener = true
	albResource.IsHTTPHandler = true
	albResource.IsClientCertificatesVerification = true
	albResource.IsDataSource = true

	var alb apploadbalancer.LoadBalancer
	listenerPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    acceptance.PluginSDKProviders(t),
		CheckDestroy: suite.testAccCheckALBLoadBalancerDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBLoadBalancerConfig_basic(albResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccDataSourceALBLoadBalancerExists(albLoadBalancerDataSourceResource, &alb),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "name", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "name", func(value string) error {
							listenerName := alb.GetListeners()[0].Name
							if value != listenerName {
								return fmt.Errorf("ALB Load Balancer's listener's name doesn't match. %s != %s", value, listenerName)
							}
							return nil
						},
					),
					statecheck.ExistsFirstElementWithAttr(
						albLoadBalancerDataSourceResource, "listener", "tls", &listenerPath,
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.client_certificates_verification.0.require_client_certificate", func(value string) error {
							requireClientCert := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetClientCertificatesVerification().GetRequireClientCertificate()
							realValue, _ := strconv.ParseBool(value)
							if realValue != requireClientCert {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification require_client_certificate doesn't match. %t != %t", realValue, requireClientCert)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.client_certificates_verification.0.bytes", func(value string) error {
							bytesVal := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetClientCertificatesVerification().GetBytes()
							if value != bytesVal {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification bytes doesn't match. %s != %s", value, bytesVal)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.sni_handler.0.handler.0.client_certificates_verification.0.require_client_certificate", func(value string) error {
							requireClientCert := alb.GetListeners()[0].GetTls().GetSniHandlers()[0].GetHandler().GetClientCertificatesVerification().GetRequireClientCertificate()
							realValue, _ := strconv.ParseBool(value)
							if realValue != requireClientCert {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification require_client_certificate doesn't match. %t != %t", realValue, requireClientCert)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.sni_handler.0.handler.0.client_certificates_verification.0.bytes", func(value string) error {
							bytesVal := alb.GetListeners()[0].GetTls().GetSniHandlers()[0].GetHandler().GetClientCertificatesVerification().GetBytes()
							if value != bytesVal {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification bytes doesn't match. %s != %s", value, bytesVal)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.client_certificates_verification.0.accept_untrusted", func(value string) error {
							acceptUntrusted := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetClientCertificatesVerification().GetAcceptUntrusted()
							realValue, _ := strconv.ParseBool(value)
							if realValue != acceptUntrusted {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification accept_untrusted doesn't match. %t != %t", realValue, acceptUntrusted)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.default_handler.0.client_certificates_verification.0.allow_expired", func(value string) error {
							allowExpired := alb.GetListeners()[0].GetTls().GetDefaultHandler().GetClientCertificatesVerification().GetAllowExpired()
							realValue, _ := strconv.ParseBool(value)
							if realValue != allowExpired {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification allow_expired doesn't match. %t != %t", realValue, allowExpired)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.sni_handler.0.handler.0.client_certificates_verification.0.accept_untrusted", func(value string) error {
							acceptUntrusted := alb.GetListeners()[0].GetTls().GetSniHandlers()[0].GetHandler().GetClientCertificatesVerification().GetAcceptUntrusted()
							realValue, _ := strconv.ParseBool(value)
							if realValue != acceptUntrusted {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification accept_untrusted doesn't match. %t != %t", realValue, acceptUntrusted)
							}
							return nil
						},
					),
					statecheck.CheckResourceSubAttrFn(
						albLoadBalancerDataSourceResource, &listenerPath, "tls.0.sni_handler.0.handler.0.client_certificates_verification.0.allow_expired", func(value string) error {
							allowExpired := alb.GetListeners()[0].GetTls().GetSniHandlers()[0].GetHandler().GetClientCertificatesVerification().GetAllowExpired()
							realValue, _ := strconv.ParseBool(value)
							if realValue != allowExpired {
								return fmt.Errorf("ALB Load Balancer's TLS handler's client certificates verification allow_expired doesn't match. %t != %t", realValue, allowExpired)
							}
							return nil
						},
					),
				),
			},
		},
	})
}

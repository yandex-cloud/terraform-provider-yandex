package acceptance

import (
	"context"
	"fmt"
	"testing"
	"time"

	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/apploadbalancer/v1"
	albsdk "github.com/yandex-cloud/go-sdk/v2/services/apploadbalancer/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	svc_alb "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/apploadbalancer/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const albBGResource = "yandex_alb_backend_group.test-bg"

func makeCookie(name string) interface{} {
	return makeCookiePath(name, "")
}

func makeCookiePath(name, path string) interface{} {
	m := map[string]interface{}{
		"name": name,
		"ttl":  sdkcommon.FormatDuration(durationpb.New(1 * time.Minute)),
	}
	if path != "" {
		m["path"] = path
	}
	return map[string]interface{}{
		"cookie": []interface{}{m},
	}
}

func makeHeader(name string) interface{} {
	return map[string]interface{}{
		"header": []interface{}{
			map[string]interface{}{
				"header_name": name,
			},
		},
	}
}

func makeConn(ip bool) interface{} {
	return map[string]interface{}{
		"connection": []interface{}{
			map[string]interface{}{
				"source_ip": ip,
			},
		},
	}
}

func TestUnitALBBackendGroupFlatternSessionAffinity(t *testing.T) {
	t.Parallel()

	affinityMap, err := svc_alb.FlattenALBHTTPSessionAffinity(&apploadbalancer.HttpBackendGroup{})
	require.NoError(t, err)
	assert.Empty(t, affinityMap)

	const (
		headerName = "x-some-header"
		cookieName = "some-cookie"
	)
	t.Run("http-header-affinity", func(t *testing.T) {
		bg := &apploadbalancer.HttpBackendGroup{
			SessionAffinity: &apploadbalancer.HttpBackendGroup_Header{
				Header: &apploadbalancer.HeaderSessionAffinity{
					HeaderName: headerName,
				},
			},
		}
		affinityMap, err = svc_alb.FlattenALBHTTPSessionAffinity(bg)
		require.NoError(t, err)
		assert.EqualValues(t, []interface{}{makeHeader(headerName)}, affinityMap)
	})

	t.Run("http-cookie-affinity", func(t *testing.T) {
		bg := &apploadbalancer.HttpBackendGroup{
			SessionAffinity: &apploadbalancer.HttpBackendGroup_Cookie{
				Cookie: &apploadbalancer.CookieSessionAffinity{
					Name: cookieName,
					Ttl:  durationpb.New(1 * time.Minute),
					Path: "foobar",
				},
			},
		}
		affinityMap, err = svc_alb.FlattenALBHTTPSessionAffinity(bg)
		require.NoError(t, err)
		assert.EqualValues(t, []interface{}{makeCookiePath(cookieName, "foobar")}, affinityMap)
	})

	t.Run("grpc-header-affinity", func(t *testing.T) {
		bg := &apploadbalancer.GrpcBackendGroup{
			SessionAffinity: &apploadbalancer.GrpcBackendGroup_Header{
				Header: &apploadbalancer.HeaderSessionAffinity{
					HeaderName: headerName,
				},
			},
		}
		affinityMap, err = svc_alb.FlattenALBGRPCSessionAffinity(bg)
		require.NoError(t, err)
		assert.EqualValues(t, []interface{}{makeHeader(headerName)}, affinityMap)
	})

	t.Run("grpc-cookie-affinity", func(t *testing.T) {
		bg := &apploadbalancer.GrpcBackendGroup{
			SessionAffinity: &apploadbalancer.GrpcBackendGroup_Cookie{
				Cookie: &apploadbalancer.CookieSessionAffinity{
					Name: cookieName,
					Ttl:  durationpb.New(1 * time.Minute),
					Path: "foobar",
				},
			},
		}
		affinityMap, err = svc_alb.FlattenALBGRPCSessionAffinity(bg)
		require.NoError(t, err)
		assert.EqualValues(t, []interface{}{makeCookiePath(cookieName, "foobar")}, affinityMap)
	})

	t.Run("stream-connection-affinity", func(t *testing.T) {
		bg := &apploadbalancer.StreamBackendGroup{
			SessionAffinity: &apploadbalancer.StreamBackendGroup_Connection{
				Connection: &apploadbalancer.ConnectionSessionAffinity{
					SourceIp: true,
				},
			},
		}
		affinityMap, err = svc_alb.FlattenALBStreamSessionAffinity(bg)
		require.NoError(t, err)
		assert.EqualValues(t, []interface{}{makeConn(true)}, affinityMap)
	})
}

func TestUnitALBBackendGroupCreateFromResource(t *testing.T) {
	t.Parallel()

	bgResource := svc_alb.ResourceYandexALBBackendGroup()

	makeBackend := func() interface{} {
		return []interface{}{
			map[string]interface{}{
				"name":             "backend1",
				"port":             8080,
				"target_group_ids": []interface{}{"tg1"},
			},
		}
	}

	t.Run("http-backend-group-cookie", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeCookiePath("cook-name", "foobar"),
			},
			"http_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetFolderId(), "test-folder")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetHttp())
		assert.NotNil(t, req.GetHttp().GetCookie())
		assert.Equal(t, 1*time.Minute, req.GetHttp().GetCookie().GetTtl().AsDuration())
		assert.Equal(t, req.GetHttp().GetCookie().GetPath(), "foobar")
	})

	t.Run("http-backend-group-header-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeHeader("hdr-name"),
			},
			"http_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetFolderId(), "test-folder")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetHttp())
		assert.NotNil(t, req.GetHttp().GetHeader())
		assert.Equal(t, "hdr-name", req.GetHttp().GetHeader().GetHeaderName())
	})

	t.Run("http-backend-group-connection-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeConn(true),
			},
			"http_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetFolderId(), "test-folder")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetHttp())
		assert.NotNil(t, req.GetHttp().GetConnection())
		assert.True(t, req.GetHttp().GetConnection().GetSourceIp())
	})

	t.Run("grpc-backend-group-cookie", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeCookiePath("cook-name", "foobar"),
			},
			"grpc_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetFolderId(), "test-folder")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetGrpc())
		assert.NotNil(t, req.GetGrpc().GetCookie())
		assert.Equal(t, req.GetGrpc().GetCookie().GetPath(), "foobar")
	})

	t.Run("grpc-backend-group-header-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeHeader("hdr-name"),
			},
			"grpc_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetFolderId(), "test-folder")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetGrpc())
		assert.NotNil(t, req.GetGrpc().GetHeader())
		assert.Equal(t, "hdr-name", req.GetGrpc().GetHeader().GetHeaderName())
	})

	t.Run("grpc-backend-group-connection-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeConn(true),
			},
			"grpc_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetFolderId(), "test-folder")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetGrpc())
		assert.NotNil(t, req.GetGrpc().GetConnection())
		assert.True(t, req.GetGrpc().GetConnection().GetSourceIp())
	})

	t.Run("stream-backend-group-connection-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeConn(true),
			},
			"stream_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetFolderId(), "test-folder")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetStream())
		assert.NotNil(t, req.GetStream().GetConnection())
		assert.True(t, req.GetStream().GetConnection().GetSourceIp())
	})

	t.Run("stream-backend-group-header-affinity-err", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeHeader("hdr-name"),
			},
			"stream_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		_, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, "test-folder")
		require.Error(t, err)
	})
}

func TestUnitALBBackendGroupUpdateFromResource(t *testing.T) {
	t.Parallel()

	bgResource := svc_alb.ResourceYandexALBBackendGroup()

	makeCookie := func(name, path string) interface{} {
		return map[string]interface{}{
			"cookie": []interface{}{
				map[string]interface{}{
					"name": name,
					"path": path,
				},
			},
		}
	}

	makeHeader := func(name string) interface{} {
		return map[string]interface{}{
			"header": []interface{}{
				map[string]interface{}{
					"header_name": name,
				},
			},
		}
	}

	makeConn := func(ip bool) interface{} {
		return map[string]interface{}{
			"connection": []interface{}{
				map[string]interface{}{
					"source_ip": ip,
				},
			},
		}
	}

	makeBackend := func() interface{} {
		return []interface{}{
			map[string]interface{}{
				"name":             "backend1",
				"port":             8080,
				"target_group_ids": []interface{}{"tg1"},
			},
		}
	}

	t.Run("http-backend-group-cookie", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeCookie("cook-name", "foo"),
			},
			"http_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetBackendGroupId(), "bgid")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetHttp())
		assert.NotNil(t, req.GetHttp().GetCookie())
		assert.Equal(t, req.GetHttp().GetCookie().GetPath(), "foo")
	})

	t.Run("http-backend-group-header-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeHeader("hdr-name"),
			},
			"http_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetBackendGroupId(), "bgid")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetHttp())
		assert.NotNil(t, req.GetHttp().GetHeader())
		assert.Equal(t, "hdr-name", req.GetHttp().GetHeader().GetHeaderName())
	})

	t.Run("http-backend-group-connection-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeConn(true),
			},
			"http_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetBackendGroupId(), "bgid")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetHttp())
		assert.NotNil(t, req.GetHttp().GetConnection())
		assert.True(t, req.GetHttp().GetConnection().GetSourceIp())
	})

	t.Run("grpc-backend-group-cookie", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeCookie("cook-name", "bar"),
			},
			"grpc_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetBackendGroupId(), "bgid")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetGrpc())
		assert.NotNil(t, req.GetGrpc().GetCookie())
		assert.Equal(t, req.GetGrpc().GetCookie().GetPath(), "bar")
	})

	t.Run("grpc-backend-group-header-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeHeader("hdr-name"),
			},
			"grpc_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetBackendGroupId(), "bgid")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetGrpc())
		assert.NotNil(t, req.GetGrpc().GetHeader())
		assert.Equal(t, "hdr-name", req.GetGrpc().GetHeader().GetHeaderName())
	})

	t.Run("grpc-backend-group-connection-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeConn(true),
			},
			"grpc_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetBackendGroupId(), "bgid")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetGrpc())
		assert.NotNil(t, req.GetGrpc().GetConnection())
		assert.True(t, req.GetGrpc().GetConnection().GetSourceIp())
	})

	t.Run("stream-backend-group-connection-affinity", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeConn(true),
			},
			"stream_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		req, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.NoError(t, err, "failed to build create request")

		assert.Equal(t, req.GetBackendGroupId(), "bgid")
		assert.Equal(t, req.GetName(), "bg-name")
		assert.NotNil(t, req.GetStream())
		assert.NotNil(t, req.GetStream().GetConnection())
		assert.True(t, req.GetStream().GetConnection().GetSourceIp())
	})

	t.Run("stream-backend-group-header-affinity-err", func(t *testing.T) {
		rawValues := map[string]interface{}{
			"id":   "bgid",
			"name": "bg-name",
			"session_affinity": []interface{}{
				makeHeader("hdr-name"),
			},
			"stream_backend": makeBackend(),
		}
		resourceData := schema.TestResourceDataRaw(t, bgResource.Schema, rawValues)

		resourceData.SetId("bgid")

		_, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)
		require.Error(t, err)
	})
}

func albBackendGroupImportStep() resource.TestStep {
	return resource.TestStep{
		ResourceName:      albBGResource,
		ImportState:       true,
		ImportStateVerify: true,
	}
}

func TestAccALBBackendGroup_basic(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	var bg apploadbalancer.BackendGroup
	bgName := acctest.RandomWithPrefix("tf-backend-group")
	folderID := acceptance.FolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccALBBackendGroupBasic(bgName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					resource.TestCheckResourceAttr(albBGResource, "name", bgName),
					resource.TestCheckResourceAttrSet(albBGResource, "folder_id"),
					resource.TestCheckResourceAttr(albBGResource, "folder_id", folderID),
					testAccCheckALBBackendGroupContainsLabel(&bg, "tf-label", "tf-label-value"),
					testAccCheckALBBackendGroupContainsLabel(&bg, "empty-label", ""),
					statecheck.CheckCreatedAtAttr(albBGResource),
					testAccCheckALBBackendGroupValues(&bg, false, false, false),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_fullWithEmptyTLS(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsHTTPBackend = true
	BGResource.IsEmptyTLS = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "http_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "weight", albDefaultBackendWeight, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "port", albDefaultPort, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "load_balancing_config.0.strict_locality", albDefaultStrictLocality, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "load_balancing_config.0.locality_aware_routing_percent", albDefaultLocalityPercent, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "load_balancing_config.0.panic_threshold", albDefaultPanicThreshold, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_sessionAffinityHeader(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsHTTPBackend = true
	BGResource.UseHeaderAffinity = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					testAccCheckALBBackendGroupHTTPBackend(&bg, albDefaultValidationContext),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "http_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "session_affinity", "header.0.header_name", albDefaultHeaderAffinity, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_sessionAffinityCookie(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsHTTPBackend = true
	BGResource.UseCookieAffinity = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					testAccCheckALBBackendGroupHTTPBackend(&bg, albDefaultValidationContext),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "http_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "session_affinity", "cookie.0.name", "cookie-name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "session_affinity", "cookie.0.path", "cookie-path", &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_fullWithHTTPBackend(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsHTTPBackend = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					testAccCheckALBBackendGroupHTTPBackend(&bg, albDefaultValidationContext),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "http_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "tls.0.sni", albDefaultSni, &backendPath,
					),
					statecheck.ExistsElementWithAttrTrimmedValue(
						albBGResource, "http_backend", "tls.0.validation_context.0.trusted_ca_bytes", albDefaultValidationContext, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "weight", albDefaultBackendWeight, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "port", albDefaultPort, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "load_balancing_config.0.strict_locality", albDefaultStrictLocality, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "load_balancing_config.0.locality_aware_routing_percent", albDefaultLocalityPercent, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "load_balancing_config.0.panic_threshold", albDefaultPanicThreshold, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "load_balancing_config.0.mode", albDefaultLoadBalancingMode, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_fullWithGRPCBackend(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsGRPCBackend = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, true, false),
					testAccCheckALBBackendGroupGRPCBackend(&bg, albDefaultValidationContext),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "grpc_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "tls.0.sni", albDefaultSni, &backendPath,
					),
					statecheck.ExistsElementWithAttrTrimmedValue(
						albBGResource, "grpc_backend", "tls.0.validation_context.0.trusted_ca_bytes", albDefaultValidationContext, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "weight", albDefaultBackendWeight, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "port", albDefaultPort, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "load_balancing_config.0.strict_locality", albDefaultStrictLocality, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "load_balancing_config.0.locality_aware_routing_percent", albDefaultLocalityPercent, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "load_balancing_config.0.panic_threshold", albDefaultPanicThreshold, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_httpBackendWithHttpHealthCheck(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsHTTPBackend = true
	BGResource.IsHTTPCheck = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "http_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.http_healthcheck.0.host", albDefaultHost, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.http_healthcheck.0.path", albDefaultPath, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.http_healthcheck.0.http2", albDefaultHTTP2, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_httpBackendWithGRPCHealthCheck(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsHTTPBackend = true
	BGResource.IsGRPCCheck = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "http_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.grpc_healthcheck.0.service_name", albDefaultServiceName, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_streamBackend(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsStreamBackend = true
	BGResource.IsHTTPCheck = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, false, true),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "stream_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "healthcheck.*.http_healthcheck.0.host", albDefaultHost, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "enable_proxy_protocol", albDefaultProxyProtocol, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_streamBackendWithProxyProtocol(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	proxyProtocol := "true"
	BGResource := albBackendGroupInfo()
	BGResource.IsStreamBackend = true
	BGResource.IsHTTPCheck = true
	BGResource.ProxyProtocol = proxyProtocol

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, false, true),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "stream_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "healthcheck.*.http_healthcheck.0.host", albDefaultHost, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "stream_backend", "enable_proxy_protocol", proxyProtocol, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_httpBackendWithStreamHealthCheck(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsHTTPBackend = true
	BGResource.IsStreamCheck = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, true, false, false),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "http_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.stream_healthcheck.0.send", albDefaultSendText, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "http_backend", "healthcheck.*.stream_healthcheck.0.receive", albDefaultReceiveText, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_grpcBackendWithHttpHealthCheck(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsGRPCBackend = true
	BGResource.IsHTTPCheck = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, true, false),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "grpc_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.http_healthcheck.0.host", albDefaultHost, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.http_healthcheck.0.path", albDefaultPath, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.http_healthcheck.0.http2", albDefaultHTTP2, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_grpcBackendWithGRPCHealthCheck(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsGRPCBackend = true
	BGResource.IsGRPCCheck = true

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, true, false),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "grpc_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.grpc_healthcheck.0.service_name", albDefaultServiceName, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAccALBBackendGroup_grpcBackendWithEmptyStreamHealthCheck(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	BGResource := albBackendGroupInfo()
	BGResource.IsGRPCBackend = true
	BGResource.IsStreamCheck = true
	BGResource.SendText = ""
	BGResource.ReceiveText = ""

	var bg apploadbalancer.BackendGroup
	backendPath := ""

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acceptance.PreCheck(t) },
		Providers:    suite.Providers(),
		CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testALBBackendGroupConfig_basic(BGResource),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
					testAccCheckALBBackendGroupValues(&bg, false, true, false),
					statecheck.ExistsFirstElementWithAttr(
						albBGResource, "grpc_backend", "name", &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.timeout", albDefaultTimeout, &backendPath,
					),
					statecheck.TestExistsElementWithAttrValue(
						albBGResource, "grpc_backend", "healthcheck.*.interval", albDefaultInterval, &backendPath,
					),
				),
			},
			albBackendGroupImportStep(),
		},
	})
}

func TestAcceptanceALBBackendGroup_HTTPBackend(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	backendPath := ""
	var bg apploadbalancer.BackendGroup

	testsTable := []struct {
		name             string
		resourceTestCase resource.TestCase
	}{
		{
			name: "use custom hc expected statuses: set expected statuses as empty array",
			resourceTestCase: resource.TestCase{
				PreCheck:     func() { acceptance.PreCheck(t) },
				Providers:    suite.Providers(),
				CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
				Steps: []resource.TestStep{
					{
						Config: testALBBackendGroupConfig_basic(func() resourceALBBackendGroupInfo {
							result := albBackendGroupInfo()

							result.IsHTTPBackend = true
							result.IsHTTPCheck = true
							result.Timeout = "1s"
							result.Interval = "1s"
							result.Path = "/"
							result.ExpectedStatuses = "[]"

							return result
						}()),
						Check: resource.ComposeTestCheckFunc(
							suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
							testAccCheckALBBackendGroupValues(&bg, true, false, false),
							statecheck.ExistsFirstElementWithAttr(
								albBGResource, "http_backend", "name", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.#", "0", &backendPath,
							),
						),
					},
					albBackendGroupImportStep(),
				},
			},
		},
		{
			name: "use custom hc expected statuses: set single expected statuses",
			resourceTestCase: resource.TestCase{
				PreCheck:     func() { acceptance.PreCheck(t) },
				Providers:    suite.Providers(),
				CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
				Steps: []resource.TestStep{
					{
						Config: testALBBackendGroupConfig_basic(func() resourceALBBackendGroupInfo {
							result := albBackendGroupInfo()

							result.IsHTTPBackend = true
							result.IsHTTPCheck = true
							result.Timeout = "1s"
							result.Interval = "1s"
							result.Path = "/"
							result.ExpectedStatuses = "[201]"

							return result
						}()),
						Check: resource.ComposeTestCheckFunc(
							suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
							testAccCheckALBBackendGroupValues(&bg, true, false, false),
							statecheck.ExistsFirstElementWithAttr(
								albBGResource, "http_backend", "name", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.#", "1", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.0", "201", &backendPath,
							),
						),
					},
					albBackendGroupImportStep(),
				},
			},
		},
		{
			name: "use custom hc expected statuses: set multiple expected statuses",
			resourceTestCase: resource.TestCase{
				PreCheck:     func() { acceptance.PreCheck(t) },
				Providers:    suite.Providers(),
				CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
				Steps: []resource.TestStep{
					{
						Config: testALBBackendGroupConfig_basic(func() resourceALBBackendGroupInfo {
							result := albBackendGroupInfo()

							result.IsHTTPBackend = true
							result.IsHTTPCheck = true
							result.Timeout = "1s"
							result.Interval = "1s"
							result.Path = "/"
							result.ExpectedStatuses = "[100, 201, 302, 403, 504]"

							return result
						}()),
						Check: resource.ComposeTestCheckFunc(
							suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
							testAccCheckALBBackendGroupValues(&bg, true, false, false),
							statecheck.ExistsFirstElementWithAttr(
								albBGResource, "http_backend", "name", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.#", "5", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.0", "100", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.1", "201", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.2", "302", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.3", "403", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "http_backend.0.healthcheck.0.http_healthcheck", "expected_statuses.4", "504", &backendPath,
							),
						),
					},
					albBackendGroupImportStep(),
				},
			},
		},
	}

	for _, testCase := range testsTable {
		testCase := testCase

		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resource.Test(t, testCase.resourceTestCase)
		})
	}
}

func TestAcceptanceALBBackendGroup_StreamBackend(t *testing.T) {
	suite := testSuite{acceptance.New(t)}
	t.Parallel()

	backendPath := ""
	var bg apploadbalancer.BackendGroup

	testsTable := []struct {
		name             string
		resourceTestCase resource.TestCase
	}{
		{
			name: "keep_connections_on_host_health_failure set to false",
			resourceTestCase: resource.TestCase{
				PreCheck:     func() { acceptance.PreCheck(t) },
				Providers:    suite.Providers(),
				CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
				Steps: []resource.TestStep{
					{
						Config: testALBBackendGroupConfig_basic(func() resourceALBBackendGroupInfo {
							result := albBackendGroupInfo()

							result.IsStreamBackend = true

							return result
						}()),
						Check: resource.ComposeTestCheckFunc(
							suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
							testAccCheckALBBackendGroupValues(&bg, false, false, true),
							statecheck.ExistsFirstElementWithAttr(
								albBGResource, "stream_backend", "name", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "stream_backend", svc_alb.KeepConnectionsOnHostHealthFailureSchemaKey, "false", &backendPath,
							),
						),
					},
					albBackendGroupImportStep(),
				},
			},
		},
		{
			name: "keep_connections_on_host_health_failure set to true",
			resourceTestCase: resource.TestCase{
				PreCheck:     func() { acceptance.PreCheck(t) },
				Providers:    suite.Providers(),
				CheckDestroy: suite.testAccCheckALBBackendGroupDestroy,
				Steps: []resource.TestStep{
					{
						Config: testALBBackendGroupConfig_basic(func() resourceALBBackendGroupInfo {
							result := albBackendGroupInfo()

							result.IsStreamBackend = true
							result.KeepConnectionsOnHostHealthFailure = true

							return result
						}()),
						Check: resource.ComposeTestCheckFunc(
							suite.testAccCheckALBBackendGroupExists(albBGResource, &bg),
							testAccCheckALBBackendGroupValues(&bg, false, false, true),
							statecheck.ExistsFirstElementWithAttr(
								albBGResource, "stream_backend", "name", &backendPath,
							),
							statecheck.TestExistsElementWithAttrValue(
								albBGResource, "stream_backend", svc_alb.KeepConnectionsOnHostHealthFailureSchemaKey, "true", &backendPath,
							),
						),
					},
					albBackendGroupImportStep(),
				},
			},
		},
	}

	for _, testCase := range testsTable {
		testCase := testCase

		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resource.Test(t, testCase.resourceTestCase)
		})
	}
}

func Test_buildALBBackendGroupCreateRequest(t *testing.T) {
	t.Parallel()

	testsTable := []struct {
		name           string
		config         map[string]interface{}
		folderID       string
		expectedResult *apploadbalancer.CreateBackendGroupRequest
		expectErr      bool
	}{
		{
			name:     "http backend: nil expected statuses slice",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"healthcheck": []interface{}{
							map[string]interface{}{
								"http_healthcheck": []interface{}{
									map[string]interface{}{
										"path":                            "/",
										svc_alb.ExpectedStatusesSchemaKey: []interface{}(nil),
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Healthchecks: []*apploadbalancer.HealthCheck{
									{
										Healthcheck: &apploadbalancer.HealthCheck_Http{
											Http: &apploadbalancer.HealthCheck_HttpHealthCheck{
												Path: "/",
											},
										},
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name:     "http backend: empty expected statuses slice",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"healthcheck": []interface{}{
							map[string]interface{}{
								"http_healthcheck": []interface{}{
									map[string]interface{}{
										"path":                            "/",
										svc_alb.ExpectedStatusesSchemaKey: []interface{}{},
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Healthchecks: []*apploadbalancer.HealthCheck{
									{
										Healthcheck: &apploadbalancer.HealthCheck_Http{
											Http: &apploadbalancer.HealthCheck_HttpHealthCheck{
												Path: "/",
											},
										},
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name:     "http backend: use expected statuses",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"healthcheck": []interface{}{
							map[string]interface{}{
								"http_healthcheck": []interface{}{
									map[string]interface{}{
										"path":                            "/",
										svc_alb.ExpectedStatusesSchemaKey: []interface{}{200, 201, 303, 502},
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Healthchecks: []*apploadbalancer.HealthCheck{
									{
										Healthcheck: &apploadbalancer.HealthCheck_Http{
											Http: &apploadbalancer.HealthCheck_HttpHealthCheck{
												Path:             "/",
												ExpectedStatuses: []int64{200, 201, 303, 502},
											},
										},
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name:     "stream backend: keep_connections_on_host_health_failure set to false",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "stream-backend-group",
				"description": "some-description",
				"stream_backend": []interface{}{
					map[string]interface{}{
						"name": "stream-backend",
						svc_alb.KeepConnectionsOnHostHealthFailureSchemaKey: false,
					},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "stream-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Stream{
					Stream: &apploadbalancer.StreamBackendGroup{
						Backends: []*apploadbalancer.StreamBackend{
							{
								Name:          "stream-backend",
								BackendWeight: wrapperspb.Int64(1),
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name:     "stream backend: keep_connections_on_host_health_failure not set",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "stream-backend-group",
				"description": "some-description",
				"stream_backend": []interface{}{
					map[string]interface{}{"name": "stream-backend"},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "stream-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Stream{
					Stream: &apploadbalancer.StreamBackendGroup{
						Backends: []*apploadbalancer.StreamBackend{
							{
								Name:          "stream-backend",
								BackendWeight: wrapperspb.Int64(1),
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name:     "stream backend: keep_connections_on_host_health_failure set to true",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "stream-backend-group",
				"description": "some-description",
				"stream_backend": []interface{}{
					map[string]interface{}{
						"name": "stream-backend",
						svc_alb.KeepConnectionsOnHostHealthFailureSchemaKey: true,
					},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "stream-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Stream{
					Stream: &apploadbalancer.StreamBackendGroup{
						Backends: []*apploadbalancer.StreamBackend{
							{
								Name:                               "stream-backend",
								BackendWeight:                      wrapperspb.Int64(1),
								KeepConnectionsOnHostHealthFailure: true,
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name:     "http backend: tls with client_certificate",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"tls": []interface{}{
							map[string]interface{}{
								"sni": "some-sni",
								"validation_context": []interface{}{
									map[string]interface{}{
										"trusted_ca_bytes": "PEM-encoded-CA",
									},
								},
								"client_certificate": []interface{}{
									map[string]interface{}{
										"certificate_id": "certificate-id",
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Tls: &apploadbalancer.BackendTls{
									Sni: "some-sni",
									ValidationContext: &apploadbalancer.ValidationContext{
										TrustedCa: &apploadbalancer.ValidationContext_TrustedCaBytes{
											TrustedCaBytes: "PEM-encoded-CA",
										},
									},
									ClientCertificate: &apploadbalancer.ClientCertificateOptions{
										CertificateId: "certificate-id",
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name:     "http backend: healthcheck tls with client_certificate",
			folderID: "some-folder",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"healthcheck": []interface{}{
							map[string]interface{}{
								"http_healthcheck": []interface{}{
									map[string]interface{}{
										"path": "/",
									},
								},
								"tls": []interface{}{
									map[string]interface{}{
										"sni": "some-sni",
										"validation_context": []interface{}{
											map[string]interface{}{
												"trusted_ca_id": "trusted-ca-id",
											},
										},
										"client_certificate": []interface{}{
											map[string]interface{}{
												"certificate_id": "certificate-id",
											},
										},
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.CreateBackendGroupRequest{
				FolderId:    "some-folder",
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.CreateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Healthchecks: []*apploadbalancer.HealthCheck{
									{
										Healthcheck: &apploadbalancer.HealthCheck_Http{
											Http: &apploadbalancer.HealthCheck_HttpHealthCheck{
												Path: "/",
											},
										},
										TransportSettings: &apploadbalancer.HealthCheck_Tls{
											Tls: &apploadbalancer.SecureTransportSettings{
												Sni: "some-sni",
												ValidationContext: &apploadbalancer.ValidationContext{
													TrustedCa: &apploadbalancer.ValidationContext_TrustedCaId{
														TrustedCaId: "trusted-ca-id",
													},
												},
												ClientCertificate: &apploadbalancer.ClientCertificateOptions{
													CertificateId: "certificate-id",
												},
											},
										},
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
	}

	for _, testCase := range testsTable {
		testCase := testCase

		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resourceData := schema.TestResourceDataRaw(t, svc_alb.ResourceYandexALBBackendGroup().Schema, testCase.config)

			actualResult, err := svc_alb.BuildALBBackendGroupCreateRequest(resourceData, testCase.folderID)

			if testCase.expectErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expectedResult, actualResult)
			}
		})
	}
}

func Test_buildALBBackendGroupUpdateRequest(t *testing.T) {
	t.Parallel()

	testsTable := []struct {
		name           string
		config         map[string]interface{}
		expectedResult *apploadbalancer.UpdateBackendGroupRequest
		expectErr      bool
	}{
		{
			name: "http backend: nil expected statuses slice",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"healthcheck": []interface{}{
							map[string]interface{}{
								"http_healthcheck": []interface{}{
									map[string]interface{}{
										"path":                            "/",
										svc_alb.ExpectedStatusesSchemaKey: []interface{}(nil),
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.UpdateBackendGroupRequest{
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.UpdateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Healthchecks: []*apploadbalancer.HealthCheck{
									{
										Healthcheck: &apploadbalancer.HealthCheck_Http{
											Http: &apploadbalancer.HealthCheck_HttpHealthCheck{
												Path: "/",
											},
										},
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name: "http backend: empty expected statuses slice",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"healthcheck": []interface{}{
							map[string]interface{}{
								"http_healthcheck": []interface{}{
									map[string]interface{}{
										"path":                            "/",
										svc_alb.ExpectedStatusesSchemaKey: []interface{}{},
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.UpdateBackendGroupRequest{
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.UpdateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Healthchecks: []*apploadbalancer.HealthCheck{
									{
										Healthcheck: &apploadbalancer.HealthCheck_Http{
											Http: &apploadbalancer.HealthCheck_HttpHealthCheck{
												Path: "/",
											},
										},
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name: "http backend: use expected statuses",
			config: map[string]interface{}{
				"name":        "http-backend-group",
				"description": "some-description",
				"http_backend": []interface{}{
					map[string]interface{}{
						"name":             "http-backend",
						"weight":           1,
						"target_group_ids": []interface{}{"target-group-id"},
						"healthcheck": []interface{}{
							map[string]interface{}{
								"http_healthcheck": []interface{}{
									map[string]interface{}{
										"path":                            "/",
										svc_alb.ExpectedStatusesSchemaKey: []interface{}{200, 201, 303, 502},
									},
								},
							},
						},
					},
				},
			},
			expectedResult: &apploadbalancer.UpdateBackendGroupRequest{
				Name:        "http-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.UpdateBackendGroupRequest_Http{
					Http: &apploadbalancer.HttpBackendGroup{
						Backends: []*apploadbalancer.HttpBackend{
							{
								Name:          "http-backend",
								BackendWeight: wrapperspb.Int64(1),
								BackendType: &apploadbalancer.HttpBackend_TargetGroups{
									TargetGroups: &apploadbalancer.TargetGroupsBackend{
										TargetGroupIds: []string{"target-group-id"},
									},
								},
								Healthchecks: []*apploadbalancer.HealthCheck{
									{
										Healthcheck: &apploadbalancer.HealthCheck_Http{
											Http: &apploadbalancer.HealthCheck_HttpHealthCheck{
												Path:             "/",
												ExpectedStatuses: []int64{200, 201, 303, 502},
											},
										},
									},
								},
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name: "stream backend: keep_connections_on_host_health_failure set to false",
			config: map[string]interface{}{
				"name":        "stream-backend-group",
				"description": "some-description",
				"stream_backend": []interface{}{
					map[string]interface{}{
						"name": "stream-backend",
						svc_alb.KeepConnectionsOnHostHealthFailureSchemaKey: false,
					},
				},
			},
			expectedResult: &apploadbalancer.UpdateBackendGroupRequest{
				Name:        "stream-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.UpdateBackendGroupRequest_Stream{
					Stream: &apploadbalancer.StreamBackendGroup{
						Backends: []*apploadbalancer.StreamBackend{
							{
								Name:          "stream-backend",
								BackendWeight: wrapperspb.Int64(1),
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name: "stream backend: keep_connections_on_host_health_failure not set",
			config: map[string]interface{}{
				"name":        "stream-backend-group",
				"description": "some-description",
				"stream_backend": []interface{}{
					map[string]interface{}{"name": "stream-backend"},
				},
			},
			expectedResult: &apploadbalancer.UpdateBackendGroupRequest{
				Name:        "stream-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.UpdateBackendGroupRequest_Stream{
					Stream: &apploadbalancer.StreamBackendGroup{
						Backends: []*apploadbalancer.StreamBackend{
							{
								Name:          "stream-backend",
								BackendWeight: wrapperspb.Int64(1),
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
		{
			name: "stream backend: keep_connections_on_host_health_failure set to true",
			config: map[string]interface{}{
				"name":        "stream-backend-group",
				"description": "some-description",
				"stream_backend": []interface{}{
					map[string]interface{}{
						"name": "stream-backend",
						svc_alb.KeepConnectionsOnHostHealthFailureSchemaKey: true,
					},
				},
			},
			expectedResult: &apploadbalancer.UpdateBackendGroupRequest{
				Name:        "stream-backend-group",
				Description: "some-description",
				Backend: &apploadbalancer.UpdateBackendGroupRequest_Stream{
					Stream: &apploadbalancer.StreamBackendGroup{
						Backends: []*apploadbalancer.StreamBackend{
							{
								Name:                               "stream-backend",
								BackendWeight:                      wrapperspb.Int64(1),
								KeepConnectionsOnHostHealthFailure: true,
							},
						},
					},
				},
				Labels: map[string]string{},
			},
		},
	}

	for _, testCase := range testsTable {
		testCase := testCase

		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resourceData := schema.TestResourceDataRaw(t, svc_alb.ResourceYandexALBBackendGroup().Schema, testCase.config)

			actualResult, err := svc_alb.BuildALBBackendGroupUpdateRequest(resourceData)

			if testCase.expectErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expectedResult, actualResult)
			}
		})
	}
}

func (suite testSuite) testAccCheckALBBackendGroupDestroy(s *terraform.State) error {
	config, configErr := suite.Config()
	if configErr != nil {
		return configErr
	}

	client := albsdk.NewBackendGroupClient(config.SDK)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_alb_backend_group" {
			continue
		}

		_, err := client.Get(context.Background(), &apploadbalancer.GetBackendGroupRequest{
			BackendGroupId: rs.Primary.ID,
		})
		if status.Code(err) != codes.NotFound {
			return fmt.Errorf("Backend Group still exists")
		}
	}

	return nil
}

func (suite testSuite) testAccCheckALBBackendGroupExists(bgName string, bg *apploadbalancer.BackendGroup) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[bgName]
		if !ok {
			return fmt.Errorf("Not found: %s", bgName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := suite.Config()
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

func testAccCheckALBBackendGroupContainsLabel(bg *apploadbalancer.BackendGroup, key string, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		v, ok := bg.Labels[key]
		if !ok {
			return fmt.Errorf("Expected label with key '%s' not found", key)
		}
		if v != value {
			return fmt.Errorf("Incorrect label value for key '%s': expected '%s' but found '%s'", key, value, v)
		}
		return nil
	}
}

func testAccALBBackendGroupBasic(name string) string {
	return fmt.Sprintf(`
resource "yandex_alb_backend_group" "test-bg" {
  name		= "%s"

  labels = {
    tf-label    = "tf-label-value"
    empty-label = ""
  }
}
`, name)
}

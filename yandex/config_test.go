package yandex

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/acceptanceenv"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
	iampb "github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
	ycsdkv2 "github.com/yandex-cloud/go-sdk/v2"
	sdkerrors "github.com/yandex-cloud/go-sdk/v2/pkg/errors"
	endpointsdk "github.com/yandex-cloud/go-sdk/v2/services/endpoint"
)

const testConfigToken = "some_special_secured_token"
const testConfigEndpoint = "endpoint.secure.me"
const testConfigCloudID = "test-cloud-id"
const testConfigFolder = "test-folder-id"
const testConfigZone = "ru-central1-a"
const testTerraformVersion = "test-terraform"

const fakeSAKeyFile = "test-fixtures/fake_service_account_key.json"

func TestConfigInitAndValidate(t *testing.T) {
	t.Parallel()

	config := Config{
		Endpoint:  testConfigEndpoint,
		FolderID:  testConfigFolder,
		CloudID:   testConfigCloudID,
		Zone:      testConfigZone,
		Token:     testConfigToken,
		Plaintext: false,
		Insecure:  false,
	}

	err := config.InitAndValidate(context.Background(), testTerraformVersion, false)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
}

func TestConfigSDKV2ConnectionOptions(t *testing.T) {
	t.Parallel()

	for _, maxRetries := range []int{0, 1, 5} {
		t.Run(fmt.Sprintf("max_retries_%d", maxRetries), func(t *testing.T) {
			config := Config{
				Endpoint:   testConfigEndpoint,
				Token:      testConfigToken,
				MaxRetries: maxRetries,
			}
			require.NoError(t, config.InitAndValidate(context.Background(), testTerraformVersion, false))
		})
	}
}

func TestConfigIAMTokenDoesNotRequireEndpointDiscovery(t *testing.T) {
	t.Parallel()

	config := Config{
		Endpoint: "unreachable.invalid:443",
		Token:    "t1.a.b",
	}
	require.NoError(t, config.InitAndValidate(context.Background(), testTerraformVersion, false))
	token, err := config.SDK.CreateIAMToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "t1.a.b", token.GetIamToken())
}

func TestConfigInitByServiceAccountKey(t *testing.T) {
	t.Parallel()

	config := Config{
		Endpoint:                       testConfigEndpoint,
		FolderID:                       testConfigFolder,
		CloudID:                        testConfigCloudID,
		Zone:                           testConfigZone,
		ServiceAccountKeyFileOrContent: fakeSAKeyFile,
		Plaintext:                      false,
		Insecure:                       false,
	}

	err := config.InitAndValidate(context.Background(), testTerraformVersion, false)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
}

func TestConfigUserAgent(t *testing.T) {
	t.Parallel()

	// make mock grpc server with ApiEndpoint service
	grpcServer := grpc.NewServer()
	mockServerImpl := &acceptanceenv.EndpointServer{}

	endpoint.RegisterApiEndpointServiceServer(grpcServer, mockServerImpl)

	l := acceptanceenv.LoopbackListener(t)
	mockServerImpl.Endpoints = []*endpoint.ApiEndpoint{
		{Id: "endpoint", Address: l.Addr().String()},
		{Id: "iam", Address: l.Addr().String()},
	}
	go func() { _ = grpcServer.Serve(l) }()
	defer grpcServer.Stop()

	// instance of sdk
	config := Config{
		Endpoint:   l.Addr().String(),
		FolderID:   testConfigFolder,
		CloudID:    testConfigCloudID,
		Zone:       testConfigZone,
		Token:      "t1.a.b",
		Insecure:   true,
		Plaintext:  true,
		MaxRetries: 4,
	}

	err := config.InitAndValidate(context.Background(), testTerraformVersion, false)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	_, err = config.SDK.GetEndpoint(ycsdkv2.IamTokenCreateEndpoint)
	require.NoError(t, err)
	_, err = endpointsdk.NewApiEndpointClient(config.SDK).List(context.Background(), &endpoint.ListApiEndpointsRequest{})
	require.NoError(t, err)

	// check user-agent value
	assert.Contains(t, mockServerImpl.UserAgent, "terraform.io")
	assert.Contains(t, mockServerImpl.UserAgent, "Terraform/")
}

func TestConfigUsesDiscoveredServiceEndpoint(t *testing.T) {
	t.Parallel()

	grpcServer := grpc.NewServer()
	mockServerImpl := &acceptanceenv.EndpointServer{}
	endpoint.RegisterApiEndpointServiceServer(grpcServer, mockServerImpl)

	l := acceptanceenv.LoopbackListener(t)
	mockServerImpl.Endpoints = []*endpoint.ApiEndpoint{
		{Id: "endpoint", Address: l.Addr().String()},
		{Id: "iam", Address: "iam.example.test:443"},
		{Id: "compute", Address: "compute.example.test:443"},
	}
	go func() { _ = grpcServer.Serve(l) }()
	defer grpcServer.Stop()

	config := Config{
		Endpoint:  l.Addr().String(),
		Token:     "t1.a.b",
		Plaintext: true,
	}
	require.NoError(t, config.InitAndValidate(context.Background(), testTerraformVersion, false))

	computeEndpoint, err := config.SDK.GetEndpoint(protoreflect.FullName("yandex.cloud.compute.v1.DiskService.Get"))
	require.NoError(t, err)
	assert.Equal(t, "compute.example.test:443", computeEndpoint.Addr)
}

func TestConfigAppliesRequestOptionsToIAMTokenExchange(t *testing.T) {
	t.Parallel()

	grpcServer := grpc.NewServer()
	endpointServer := &acceptanceenv.EndpointServer{}
	iamServer := &iamTokenMockServer{}
	endpoint.RegisterApiEndpointServiceServer(grpcServer, endpointServer)
	iampb.RegisterIamTokenServiceServer(grpcServer, iamServer)

	l := acceptanceenv.LoopbackListener(t)
	endpointServer.Endpoints = []*endpoint.ApiEndpoint{
		{Id: "endpoint", Address: l.Addr().String()},
		{Id: "iam", Address: l.Addr().String()},
	}
	go func() { _ = grpcServer.Serve(l) }()
	defer grpcServer.Stop()

	config := Config{
		Endpoint:  l.Addr().String(),
		Token:     "oauth-token",
		Plaintext: true,
	}
	require.NoError(t, config.InitAndValidate(context.Background(), testTerraformVersion, false))
	_, err := config.SDK.CreateIAMToken(context.Background())
	require.NoError(t, err)

	userAgent := iamServer.metadata.Get("user-agent")
	require.NotEmpty(t, userAgent)
	assert.Contains(t, userAgent[0], "terraform.io")
	assert.NotEmpty(t, iamServer.metadata.Get("idempotency-key"))
	assert.NotEmpty(t, iamServer.metadata.Get("x-request-id"))
	assert.NotEmpty(t, iamServer.metadata.Get("x-client-trace-id"))
}

func TestConfigShutdownClosesIAMConnection(t *testing.T) {
	t.Parallel()

	server := grpc.NewServer()
	discovery := &acceptanceenv.EndpointServer{}
	endpoint.RegisterApiEndpointServiceServer(server, discovery)
	iampb.RegisterIamTokenServiceServer(server, &iamTokenMockServer{})

	// Discovery and IAM use separate connections to the same test server.
	var open atomic.Int32
	ts := httptest.NewUnstartedServer(server)
	ts.EnableHTTP2 = true
	ts.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			open.Add(1)
		case http.StateClosed:
			open.Add(-1)
		}
	}
	addr := ts.Listener.Addr().String()
	discovery.Endpoints = []*endpoint.ApiEndpoint{{Id: "iam", Address: addr}}
	ts.StartTLS()
	defer ts.Close()

	config := Config{Endpoint: addr, Token: "oauth-token", Insecure: true}
	require.NoError(t, config.InitAndValidate(t.Context(), testTerraformVersion, false))
	_, err := config.SDK.CreateIAMToken(t.Context())
	require.NoError(t, err)

	require.NoError(t, config.SDK.Shutdown(t.Context()))
	require.Eventually(t, func() bool { return open.Load() == 0 }, 5*time.Second, 10*time.Millisecond)
}

func TestConfigShutdownDuringIAMDiscovery(t *testing.T) {
	t.Parallel()

	l := acceptanceenv.LoopbackListener(t)
	addr := l.Addr().String()
	config := Config{Endpoint: addr, Token: "oauth-token", Plaintext: true}
	require.NoError(t, config.InitAndValidate(t.Context(), testTerraformVersion, false))

	// Hold the discovery response until shutdown returns. Waiting for discovery
	// in Shutdown would make the token request hit its deadline.
	server := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := config.SDK.Shutdown(ctx); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}))
	endpoint.RegisterApiEndpointServiceServer(server, &acceptanceenv.EndpointServer{
		Endpoints: []*endpoint.ApiEndpoint{{Id: "iam", Address: addr}},
	})
	go func() { _ = server.Serve(l) }()
	defer server.Stop()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := config.SDK.CreateIAMToken(ctx)
	require.NoError(t, ctx.Err())
	require.ErrorIs(t, err, sdkerrors.ErrConnContextClosed)
}

func TestConfigPreservesMaxRetriesSemantics(t *testing.T) {
	t.Parallel()

	grpcServer := grpc.NewServer()
	endpointServer := &acceptanceenv.EndpointServer{ListError: status.Error(codes.Unavailable, "try again")}
	endpoint.RegisterApiEndpointServiceServer(grpcServer, endpointServer)

	l := acceptanceenv.LoopbackListener(t)
	go func() { _ = grpcServer.Serve(l) }()
	defer grpcServer.Stop()

	config := Config{
		Endpoint:   l.Addr().String(),
		Token:      "t1.a.b",
		Plaintext:  true,
		MaxRetries: 3,
	}
	require.NoError(t, config.InitAndValidate(context.Background(), testTerraformVersion, false))
	_, err := config.SDK.GetEndpoint(ycsdkv2.IamTokenCreateEndpoint)
	require.Error(t, err)
	assert.Equal(t, 3, endpointServer.ListCalls)
}

type iamTokenMockServer struct {
	iampb.UnimplementedIamTokenServiceServer
	metadata metadata.MD
}

func (s *iamTokenMockServer) Create(
	ctx context.Context,
	_ *iampb.CreateIamTokenRequest,
) (*iampb.CreateIamTokenResponse, error) {
	s.metadata, _ = metadata.FromIncomingContext(ctx)
	return &iampb.CreateIamTokenResponse{
		IamToken:  "iam-token",
		ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)),
	}, nil
}

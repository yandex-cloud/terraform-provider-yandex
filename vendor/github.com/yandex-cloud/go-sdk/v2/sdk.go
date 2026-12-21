package sdk

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	grpccreds "google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/yandex-cloud/go-sdk/v2/credentials"
	"github.com/yandex-cloud/go-sdk/v2/pkg/authentication"
	"github.com/yandex-cloud/go-sdk/v2/pkg/endpoints"
	"github.com/yandex-cloud/go-sdk/v2/pkg/log"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options/retry"
	"github.com/yandex-cloud/go-sdk/v2/pkg/transport"
	transportgrpc "github.com/yandex-cloud/go-sdk/v2/pkg/transport/grpc"
	transportauth "github.com/yandex-cloud/go-sdk/v2/pkg/transport/middleware/authentication"
	endpointssdk "github.com/yandex-cloud/go-sdk/v2/services/endpoints"
	endpointpb "github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
)

var IamTokenCreateEndpoint = protoreflect.FullName("yandex.cloud.iam.v1.IamTokenService.Create")

var _ transport.Connector = (*SDK)(nil)

// SDK provides a client connection wrapper managing connection pooling and endpoint resolution for gRPC services.
type SDK struct {
	ctx                context.Context
	connPool           *transportgrpc.ConnPool
	conn               transport.Connector
	authenticator      authentication.Authenticator
	closeAuthenticator func(context.Context) error
	endpointResolver   endpoints.EndpointsResolver
}

// Build initializes and configures an SDK instance with the provided options and context.
// It applies default configurations and validates necessary parameters like credentials and endpoints.
// Returns an SDK instance or an error if initialization fails.
func Build(ctx context.Context, opts ...options.Option) (*SDK, error) {
	buildOptions := options.DefaultOptions()
	for _, opt := range opts {
		opt(buildOptions)
	}
	if buildOptions.Credentials == nil {
		return nil, fmt.Errorf("credentials must be provided")
	}

	logger := zap.NewNop()
	if buildOptions.Logger != nil {
		logger = buildOptions.Logger
	}

	if injector, ok := buildOptions.Credentials.(log.LogInjector); ok {
		injector.InjectLogger(logger)
	}

	var err error
	if buildOptions.EndpointsResolver == nil {
		buildOptions.EndpointsResolver, err = discoverEndpoints(ctx, buildOptions.DiscoveryEndpoint, buildOptions.TransportOptions()...)
		if err != nil {
			return nil, fmt.Errorf("failed to get endpointsResolver: %w", err)
		}
	}

	if buildOptions.Authenticator == nil {
		ep, err := buildOptions.IAMEndpoint(ctx, IamTokenCreateEndpoint)
		if err != nil {
			return nil, fmt.Errorf("failed to create authenticator: %w", err)
		}
		auth, err := authentication.NewAuthenticatorFromEndpoint(logger, buildOptions.Credentials, ep)
		if err != nil {
			return nil, fmt.Errorf("failed to create authenticator: %w", err)
		}
		buildOptions.Authenticator = auth
		buildOptions.CloseAuthenticator = auth.Shutdown
	}

	if injector, ok := buildOptions.Authenticator.(log.LogInjector); ok {
		injector.InjectLogger(
			logger,
		)
	}

	dialOpts := []grpc.DialOption{
		grpc.WithUserAgent(userAgent()),
	}

	if buildOptions.Keepalive != nil {
		dialOpts = append(dialOpts, grpc.WithKeepaliveParams(*buildOptions.Keepalive))
	}

	if _, ok := buildOptions.Credentials.(*credentials.NoCredentials); !ok {
		tokenMiddleware := transportauth.NewIAMTokenMiddleware(buildOptions.Authenticator, transportauth.WithLogger(logger))
		dialOpts = append(dialOpts,
			grpc.WithChainUnaryInterceptor(tokenMiddleware.InterceptUnary),
			grpc.WithChainStreamInterceptor(tokenMiddleware.InterceptStream),
		)
	}

	dialOpts = append(dialOpts, buildOptions.TransportOptions()...)

	if buildOptions.DefaultRetryOptions {
		retryOpt, err := retry.DefaultRetryDialOption()
		if err != nil {
			return nil, fmt.Errorf("failed to apply default retry options: %w", err)
		}
		dialOpts = append(dialOpts, retryOpt)
	}

	if len(buildOptions.RetryOptions) > 0 {
		retryOpt, err := retry.RetryDialOption(buildOptions.RetryOptions...)
		if err != nil {
			return nil, fmt.Errorf("failed to apply retry options: %w", err)
		}
		dialOpts = append(dialOpts, retryOpt)
	}

	dialOpts = append(dialOpts, buildOptions.CustomDialOpts...)

	connectionPool := transportgrpc.NewConnPool(dialOpts)
	return &SDK{
		ctx:                ctx,
		conn:               transport.NewConnector(buildOptions.EndpointsResolver, connectionPool),
		endpointResolver:   buildOptions.EndpointsResolver,
		connPool:           connectionPool,
		authenticator:      buildOptions.Authenticator,
		closeAuthenticator: buildOptions.CloseAuthenticator,
	}, nil
}

// GetConnection retrieves a gRPC client connection for the specified method with optional call options.
func (sdk *SDK) GetConnection(ctx context.Context, method protoreflect.FullName, opts ...grpc.CallOption) (grpc.ClientConnInterface, error) {
	return sdk.conn.GetConnection(ctx, method, opts...)
}

// Shutdown gracefully terminates the SDK by closing all active gRPC connections in the connection pool.
func (sdk *SDK) Shutdown(ctx context.Context) error {
	err := sdk.connPool.Shutdown(ctx)
	if sdk.closeAuthenticator != nil {
		return errors.Join(err, sdk.closeAuthenticator(ctx))
	}
	return err
}

// userAgent returns the User-Agent string that includes the SDK name and its version, read from the build info.
func userAgent() string {
	cloudUserAgent := "yandex-cloud/go-sdk-v2"
	version := "unknown"

	if build, ok := debug.ReadBuildInfo(); ok {
		if build.Main.Version != "" {
			version = build.Main.Version
		}
	}

	return fmt.Sprintf("%s/%s", cloudUserAgent, version)
}

// DiscoverEndpoints loads the public service catalog for reuse across SDK instances.
// Pass the result to options.WithEndpointsResolver. Each SDK retains its own
// credentials and connection pool. An empty address selects the default endpoint.
func DiscoverEndpoints(ctx context.Context, discoveryEndpoint string, tlsConfig *tls.Config) (endpoints.EndpointsResolver, error) {
	return discoverEndpoints(ctx, discoveryEndpoint, grpc.WithTransportCredentials(grpccreds.NewTLS(tlsConfig)))
}

func discoverEndpoints(ctx context.Context, discoveryEndpoint string, transportOptions ...grpc.DialOption) (endpoints.EndpointsResolver, error) {
	if discoveryEndpoint == "" {
		discoveryEndpoint = options.DefaultOptions().DiscoveryEndpoint
	}

	// Discovery runs before the SDK connection pool exists.
	conn, err := grpc.NewClient(discoveryEndpoint, transportOptions...)
	if err != nil {
		return nil, fmt.Errorf("create discovery client: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	resp, err := endpointpb.NewApiEndpointServiceClient(conn).List(ctx, &endpointpb.ListApiEndpointsRequest{})
	if err != nil {
		return nil, fmt.Errorf("failed to list endpoints: %w", err)
	}
	addresses := make(map[string]string, len(resp.Endpoints)+1)
	for _, ep := range resp.Endpoints {
		addresses[ep.GetId()] = ep.GetAddress()
	}
	addresses["endpoint"] = discoveryEndpoint
	return NewServiceEndpointsResolver(addresses), nil
}

// NewServiceEndpointsResolver builds a public resolver from service IDs and
// addresses, for example {"compute":"compute.example.com:443"}. It requires
// no discovery RPC and does not fall back to another environment.
func NewServiceEndpointsResolver(addresses map[string]string) *endpoints.PrefixEndpointsResolver {
	p2e := make(endpoints.PrefixToEndpoint)
	for prefix, id := range endpointssdk.DynamicEndpoints {
		if addr := addresses[id]; addr != "" {
			p2e[prefix] = endpoints.NewEndpointParams(addr)
		}
	}
	if addr := addresses["endpoint"]; addr != "" {
		p2e["yandex.cloud.endpoint"] = endpoints.NewEndpointParams(addr)
	}
	return endpoints.NewPrefixEndpointsResolver(p2e)
}

// KnownServices returns the sorted public service IDs covered by the prefix
// resolver. Arbitrary custom resolvers cannot be enumerated and return nil.
func (sdk *SDK) KnownServices() []string {
	resolver, ok := sdk.endpointResolver.(*endpoints.PrefixEndpointsResolver)
	if !ok {
		return nil
	}
	prefixes := resolver.PrefixToEndpoint()
	var ids []string
	for prefix, id := range endpointssdk.DynamicEndpoints {
		if ep := prefixes.Get(prefix); ep != nil && ep.Addr != "" {
			ids = append(ids, id)
		}
	}
	if ep := prefixes.Get("yandex.cloud.endpoint"); ep != nil && ep.Addr != "" {
		ids = append(ids, "endpoint")
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (sdk *SDK) CreateIAMToken(ctx context.Context) (authentication.IamToken, error) {
	return sdk.authenticator.CreateIAMToken(ctx)
}

func (sdk *SDK) GetEndpoint(method protoreflect.FullName) (*endpoints.Endpoint, error) {
	return sdk.endpointResolver.Endpoint(sdk.ctx, method)
}

func (sdk *SDK) WithEndpoints(resolver *endpoints.PrefixEndpointsResolver) *SDK {
	return sdk.WithEndpointsResolver(resolver)
}

// WithEndpointsResolver returns a view with the supplied resolver and shared
// connection pools. Shutting down any view shuts down all of them.
func (sdk *SDK) WithEndpointsResolver(resolver endpoints.EndpointsResolver) *SDK {
	view := *sdk
	view.conn = transport.NewConnector(resolver, sdk.connPool)
	view.endpointResolver = resolver
	return &view
}

// Deprecated: use WithEndpointsResolver.
func (sdk *SDK) WithEnpointsResolver(resolver endpoints.EndpointsResolver) *SDK {
	return sdk.WithEndpointsResolver(resolver)
}

// WithEndpoint returns a new SDK that overrides a single endpoint by proto prefix,
// keeping all other endpoints from the current resolver intact. Falls back to a
// resolver containing only the override if the current resolver is not prefix-based.
func (sdk *SDK) WithEndpoint(prefix protoreflect.FullName, params *endpoints.EndpointParams) *SDK {
	override := endpoints.PrefixToEndpoint{prefix: params}

	var merged endpoints.PrefixToEndpoint
	if base, ok := sdk.endpointResolver.(*endpoints.PrefixEndpointsResolver); ok {
		merged = base.PrefixToEndpoint().Merge(override)
	} else {
		merged = override
	}
	return sdk.WithEndpoints(endpoints.NewPrefixEndpointsResolver(merged))
}

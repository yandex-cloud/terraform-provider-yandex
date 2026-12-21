package transport

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/yandex-cloud/go-sdk/v2/pkg/endpoints"
	transportgrpc "github.com/yandex-cloud/go-sdk/v2/pkg/transport/grpc"
)

// Connector is an interface for retrieving gRPC client connections to specified methods with context and options.
type Connector interface {
	GetConnection(ctx context.Context, method protoreflect.FullName, opts ...grpc.CallOption) (grpc.ClientConnInterface, error)
}

var _ Connector = &ConnectorImpl{}

// ConnectorImpl is an implementation of the Connector interface, managing gRPC connections using endpoints resolution and pooling.
type ConnectorImpl struct {
	endpointsResolver endpoints.EndpointsResolver
	connectionPool    *transportgrpc.ConnPool
}

// NewConnector initializes and returns a ConnectorImpl instance with the provided endpoints resolver and connection pool.
func NewConnector(endpoints endpoints.EndpointsResolver, connectionPool *transportgrpc.ConnPool) *ConnectorImpl {
	return &ConnectorImpl{
		endpointsResolver: endpoints,
		connectionPool:    connectionPool,
	}
}

// GetConnection retrieves a gRPC client connection for the given method, resolving the endpoint via the endpointsResolver.
func (c *ConnectorImpl) GetConnection(ctx context.Context, method protoreflect.FullName, opts ...grpc.CallOption) (grpc.ClientConnInterface, error) {
	ep, err := c.endpointsResolver.Endpoint(ctx, method, opts...)
	if err != nil {
		return nil, err
	}

	return c.connectionPool.GetConn(ctx, ep)
}

// SingleConnector provides a gRPC connection handler using a single predefined endpoint resolver.
type SingleConnector struct {
	ep   *endpoints.Endpoint
	pool *transportgrpc.ConnPool
}

// NewSingleConnector reuses one gRPC connection to the specified address.
// Call Shutdown when the connector is no longer needed.
func NewSingleConnector(addr string, opts ...grpc.DialOption) *SingleConnector {
	return &SingleConnector{
		ep:   &endpoints.Endpoint{Addr: addr, DialOptions: opts},
		pool: transportgrpc.NewConnPool(nil),
	}
}

// GetConnection retrieves a gRPC client connection for the specified method and options, resolving the appropriate endpoint.
func (s *SingleConnector) GetConnection(ctx context.Context, method protoreflect.FullName, opts ...grpc.CallOption) (grpc.ClientConnInterface, error) {
	return s.pool.GetConn(ctx, s.ep)
}

// Shutdown closes the connection shared by all requests to this endpoint.
func (s *SingleConnector) Shutdown(ctx context.Context) error {
	return s.pool.Shutdown(ctx)
}

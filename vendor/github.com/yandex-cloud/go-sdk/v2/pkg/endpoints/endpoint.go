package endpoints

import (
	"google.golang.org/grpc"
)

// Endpoint represents a gRPC connection target with specific connection options.
type Endpoint struct {
	// Addr is endpoint address in host:port format.
	Addr string
	// DialOptions is Endpoint specific connect options.
	// Typical options:
	// * 'plaintext': grpc.WithTransportCredentials(insecure.NewCredentials())
	// * 'insecure': grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{ InsecureSkipVerify: true }))
	DialOptions []grpc.DialOption
}

// defaultTLS marks the fallback added by EndpointParams.Build for standalone
// callers. It must not override SDK credentials when a connection is pooled.
type defaultTLS struct{ grpc.DialOption }

// ClientOptions merges the endpoint's options with client defaults. Explicit
// endpoint settings win. The implicit TLS fallback has the lowest priority.
func (ep *Endpoint) ClientOptions(defaults ...grpc.DialOption) []grpc.DialOption {
	opts := make([]grpc.DialOption, 0, len(defaults)+len(ep.DialOptions))
	local := ep.DialOptions
	if len(local) > 0 {
		if _, implicit := local[0].(defaultTLS); implicit {
			opts = append(opts, local[0])
			local = local[1:]
		}
	}
	opts = append(opts, defaults...)
	return append(opts, local...)
}

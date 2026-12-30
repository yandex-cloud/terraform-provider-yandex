package envlookup

import (
	"context"
	"crypto/tls"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	endpointpb "github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/pkg/endpoints"
	sdkerrors "github.com/yandex-cloud/go-sdk/v2/pkg/errors"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type Transport struct {
	Endpoint            string
	Plaintext, Insecure bool
}

func EnvironmentTransport() Transport {
	plaintext, _ := strconv.ParseBool(os.Getenv("YC_PLAINTEXT"))
	insecure, _ := strconv.ParseBool(os.Getenv("YC_INSECURE"))
	return Transport{Endpoint: os.Getenv("YC_ENDPOINT"), Plaintext: plaintext, Insecure: insecure}.normalized()
}

func (transport Transport) normalized() Transport {
	if transport.Endpoint == "" {
		transport.Endpoint = common.DefaultEndpoint
	}
	return transport
}

func (transport Transport) options() []options.Option {
	opts := []options.Option{options.WithDiscoveryEndpoint(transport.normalized().Endpoint)}
	if transport.Plaintext {
		opts = append(opts, options.WithPlaintext())
	}
	if transport.Insecure {
		opts = append(opts, options.WithTLSConfig(&tls.Config{InsecureSkipVerify: true}))
	}
	return opts
}

var catalogs resultCache[Transport, *catalog]

type catalog struct {
	endpoints.EndpointsResolver
	transport Transport
}

func (c *catalog) Endpoint(ctx context.Context, method protoreflect.FullName, opts ...grpc.CallOption) (*endpoints.Endpoint, error) {
	endpoint, err := c.EndpointsResolver.Endpoint(ctx, method, opts...)
	var missing *sdkerrors.EndpointNotFoundError
	if errors.As(err, &missing) {
		// A successful List can be incomplete. Let a new SDK discover again,
		// without changing the catalog or client already in use.
		catalogs.invalidate(c.transport, c)
	}
	return endpoint, err
}

func DiscoverEndpoints(ctx context.Context, endpoint string, plaintext, insecure bool) (endpoints.EndpointsResolver, error) {
	return Transport{Endpoint: endpoint, Plaintext: plaintext, Insecure: insecure}.endpoints(ctx)
}

func (transport Transport) endpoints(ctx context.Context) (endpoints.EndpointsResolver, error) {
	transport = transport.normalized()
	loaded, err := catalogs.get(transport, func() (*catalog, error) {
		resolver, err := transport.discover(ctx)
		if err != nil {
			return nil, err
		}
		return &catalog{EndpointsResolver: resolver, transport: transport}, nil
	})
	if err != nil {
		return nil, err
	}
	return loaded, nil
}

func (transport Transport) discover(ctx context.Context) (endpoints.EndpointsResolver, error) {
	if !transport.Plaintext {
		return ycsdk.DiscoverEndpoints(ctx, transport.Endpoint, &tls.Config{InsecureSkipVerify: transport.Insecure})
	}

	// The SDK's public DiscoverEndpoints helper accepts only TLS.
	opts := options.DefaultOptions()
	options.WithPlaintext()(opts)
	conn, err := grpc.NewClient(transport.Endpoint, opts.TransportOptions()...)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}
	response, err := endpointpb.NewApiEndpointServiceClient(conn).List(ctx, &endpointpb.ListApiEndpointsRequest{})
	if err != nil {
		return nil, err
	}
	addresses := make(map[string]string, len(response.GetEndpoints())+1)
	for _, endpoint := range response.GetEndpoints() {
		addresses[endpoint.GetId()] = endpoint.GetAddress()
	}
	addresses["endpoint"] = transport.Endpoint
	return ycsdk.NewServiceEndpointsResolver(addresses), nil
}

// resultCache only shares successful non-empty results. Calls for different
// keys proceed independently.
type resultCache[K comparable, V comparable] struct {
	entries sync.Map
}

type result[V comparable] struct {
	mu    sync.Mutex
	value V
}

func (c *resultCache[K, V]) get(key K, fetch func() (V, error)) (V, error) {
	raw, ok := c.entries.Load(key)
	if !ok {
		raw, _ = c.entries.LoadOrStore(key, &result[V]{})
	}
	entry := raw.(*result[V])
	entry.mu.Lock()
	defer entry.mu.Unlock()
	var empty V
	if entry.value != empty {
		return entry.value, nil
	}
	value, err := fetch()
	if err == nil {
		entry.value = value
	}
	return value, err
}

// An older SDK may report a missing endpoint after another SDK has already
// refreshed the catalog. Invalidate only the catalog that reported the miss.
func (c *resultCache[K, V]) invalidate(key K, value V) {
	raw, ok := c.entries.Load(key)
	if !ok {
		return
	}
	entry := raw.(*result[V])
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.value == value {
		var empty V
		entry.value = empty
	}
}

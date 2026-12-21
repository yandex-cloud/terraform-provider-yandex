# Go SDK

{% note info "Текущая версия" %}

{% include [VERSION](./VERSION) %}

{% endnote %}

Yandex Cloud Go SDK for public and private APIs.

The module contains:

- SDK construction in the module root and common code in `credentials` and `pkg`;
- private environment endpoint resolvers in `ycpendpoints`;
- generated public clients in `services`;
- private SDK construction in `private`;
- generated private clients in `private/services`.

Generated clients use protobuf packages from `a.yandex-team.ru/cloudia/go-api`.

The public SDK discovers service endpoints automatically. Private environments have
different endpoint maps, so `private.Build` requires an explicit
`options.WithEndpointsResolver(...)`.

Use `ycpendpoints.StableEndpoints()` for deployed services and
`ycpendpoints.UnstableEndpoints()` for interactive tools.

## Migrating clients

- Pass the result of `sdk.DiscoverEndpoints(ctx, address, tlsConfig)` to
  `options.WithEndpointsResolver` to share a catalog across SDK instances.
  Pass the same TLS settings to each SDK with `options.WithTLSConfig`.
  Each SDK owns its connections and credentials. Call `Shutdown` on each instance.
- For a fixed service map, use `sdk.NewServiceEndpointsResolver` with public
  service IDs such as `compute` and `iam`. A pre-issued IAM token can be used
  without an IAM endpoint. Token exchange and delegation require IAM.
  `client.KnownServices()` lists the public services mapped by a prefix resolver.
- `options.WithDialTimeout` bounds connection establishment for discovery,
  IAM and service RPCs. Use a request context to bound the complete call.
- For delegation, pass `authentication.WithAuthAsServiceAccount(id)` or
  `authentication.WithAuthAsServiceAccounts(getID)` from
  `pkg/transport/middleware/authentication` as a gRPC call option.
- Use `client.WrapOperation(raw, err)` for a public gRPC operation, or
  `operation.NewRawOperation(opClient, raw)` with a separate polling client.
  `op.Wait(ctx)` returns the decoded response and an error. Generated clients
  already return typed operations.
- For a gRPC client that already registers a different set of Cloud protobuf
  descriptors, use `poll.Wait(ctx, op, get)` from `pkg/operation/poll`. Supply a
  getter that accepts an operation ID and returns the same type as `op`. The
  polling package does not register any Cloud API descriptors.
- For clients migrating from `cloud-go/sdk/pkg/requestid`, use
  `requestid.LegacyClientRequestIDInterceptor()` from `pkg/transport/middleware/requestid`.
  It keeps the original error text and reads server IDs only from response headers.
  `Interceptor()` and `ClientRequestIDInterceptor()` keep the SDK's `x-` field names,
  trailer fallback and error unwrapping.
- For per-call retries, register `retry.WithDefaultInterceptor()` from
  `pkg/transport/middleware/retry` via `options.WithCustomDialOptions`.
  Pass `retry.WithMax(n)` to a unary RPC to allow up to `n` additional attempts.
  Choose either per-call retries or a service-wide policy from `pkg/options/retry`
  for a given method to avoid multiplying attempts.

## Build and test

```sh
make build
make test
```

## Generate clients

Generation requires the `task` command. The `go-api` checkout must match the version
pinned in `go.mod`.

```sh
make generate
```

The command regenerates public and private descriptors through `go-api` and then runs
`api-tools/sdkgen-v2` for both APIs. Use `make generate-public` or
`make generate-private` to regenerate one part. The `go-api` and generator locations
can be overridden with `GO_API_DIR` and `SDKGEN_DIR`.

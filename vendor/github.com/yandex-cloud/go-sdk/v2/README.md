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

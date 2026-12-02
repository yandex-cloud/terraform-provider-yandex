package providerconfig

const (
	DefaultEndpoint     = "grpc.yandex-query.cloud.yandex.net:2135"
	EndpointDescription = "The Yandex Query API endpoint, default value is **" + DefaultEndpoint + "**.\n" +
		"This can also be defined by environment variable `YC_YQ_ENDPOINT`."
)

package providerconfig

const (
	DefaultEndpoint      = "message-queue.api.cloud.yandex.net"
	EndpointDescription  = "Yandex Cloud Message Queue service endpoint. Default value is **" + DefaultEndpoint + "**."
	AccessKeyDescription = "Yandex Cloud Message Queue service access key, which is used when a YMQ queue resource doesn't have an access key explicitly specified.\n" +
		"  This can also be specified using environment variable `YC_MESSAGE_QUEUE_ACCESS_KEY`."
	SecretKeyDescription = "Yandex Cloud Message Queue service secret key, which is used when a YMQ queue resource doesn't have a secret key explicitly specified.\n" +
		"This can also be specified using environment variable `YC_MESSAGE_QUEUE_SECRET_KEY`."
)

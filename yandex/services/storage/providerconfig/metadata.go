package providerconfig

const (
	DefaultEndpoint      = "storage.yandexcloud.net"
	EndpointDescription  = "Yandex Cloud [Object Storage Endpoint](https://yandex.cloud/docs/storage/s3/#request-url), which is used to connect to `S3 API`. Default value is **" + DefaultEndpoint + "**."
	AccessKeyDescription = "Yandex Cloud Object Storage access key, which is used when a storage data/resource doesn't have an access key explicitly specified. \n" +
		"This can also be specified using environment variable `YC_STORAGE_ACCESS_KEY`."
	SecretKeyDescription = "Yandex Cloud Object Storage secret key, which is used when a storage data/resource doesn't have a secret key explicitly specified.\n" +
		"This can also be specified using environment variable `YC_STORAGE_SECRET_KEY`."
	SharedCredentialsFileDescription = "Shared credentials file path.\nSupported keys: `storage_access_key` and `storage_secret_key`.\n\n" +
		"~> The `storage_access_key` and `storage_secret_key` attributes from the shared credentials file are used only when the provider and a storage data/resource do not have an access/secret keys explicitly specified.\n"
	ProfileDescription = "Profile name to use in the shared credentials file. Default value is `default`."
)

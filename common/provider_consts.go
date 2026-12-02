package common

import (
	datalensconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/datalens/providerconfig"
	messagequeueconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/message_queue/providerconfig"
	storageconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/providerconfig"
	yqconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/providerconfig"
)

const (
	DefaultMaxRetries = 5
	DefaultEndpoint   = "api.cloud.yandex.net:443"
	// Deprecated: use yandex/services/storage/providerconfig.DefaultEndpoint.
	DefaultStorageEndpoint = storageconfig.DefaultEndpoint
	// Deprecated: use yandex/services/message_queue/providerconfig.DefaultEndpoint.
	DefaultYMQEndpoint = messagequeueconfig.DefaultEndpoint
	DefaultRegion      = "ru-central1"
	// Deprecated: use yandex/services/yandex_query/providerconfig.DefaultEndpoint.
	DefaultYQEndpoint = yqconfig.DefaultEndpoint
	// Deprecated: use yandex/services/datalens/providerconfig.DefaultEndpoint.
	DefaultDatalensEndpoint = datalensconfig.DefaultEndpoint
)

// Descriptions preserves the legacy description catalog and its map override semantics.
// New service fields can use service-owned descriptions without extending this catalog.
var Descriptions = map[string]string{
	"endpoint": "The endpoint for API calls, default value is **" + DefaultEndpoint + "**.\n" +
		"This can also be defined by environment variable `YC_ENDPOINT`.",

	"folder_id": "The ID of the [Folder](https://yandex.cloud/docs/resource-manager/concepts/resources-hierarchy#folder) to operate under, if not specified by a given resource.\n" +
		"This can also be specified using environment variable `YC_FOLDER_ID`.",

	"cloud_id": "The ID of the [Cloud](https://yandex.cloud/docs/resource-manager/concepts/resources-hierarchy#cloud) to apply any resources to.\n" +
		"This can also be specified using environment variable `YC_CLOUD_ID`.",

	"region_id": "[The region](https://yandex.cloud/docs/overview/concepts/region) where operations will take place. For example `ru-central1`.",

	"zone": "The default [availability zone](https://yandex.cloud/docs/overview/concepts/geo-scope) to operate under, if not specified by a given resource.\n" +
		"This can also be specified using environment variable `YC_ZONE`.",

	"token": "Security token or IAM token used for authentication in Yandex Cloud.\n" +
		"Check [documentation](https://yandex.cloud/docs/iam/operations/iam-token/create) about how to create IAM token. This can also be specified using environment variable `YC_TOKEN`.",

	"service_account_key_file": "Contains either a path to or the contents of the [Service Account file](https://yandex.cloud/docs/iam/concepts/authorization/key) in JSON format.\n" +
		"This can also be specified using environment variable `YC_SERVICE_ACCOUNT_KEY_FILE`. You can read how to create service account key file [here](https://yandex.cloud/docs/iam/operations/iam-token/create-for-sa#keys-create).\n\n" +
		"~> Only one of `token` or `service_account_key_file` must be specified.\n\n" +
		"~> One can authenticate via instance service account from inside a compute instance. In order to use this method, omit both `token`/`service_account_key_file` and attach service account to the instance. [Working with Yandex Cloud from inside an instance](https://yandex.cloud/docs/compute/operations/vm-connect/auth-inside-vm).\n\n",

	"insecure": "Explicitly allow the provider to perform \"insecure\" SSL requests. If omitted, default value is `false`.",

	"plaintext": "Disable use of TLS. Default value is `false`.",

	"max_retries": "This is the maximum number of times an API call is retried, in the case where requests are being throttled or experiencing transient failures. The delay between the subsequent API calls increases exponentially.",

	"organization_id": "The ID of the [Cloud Organization](https://yandex.cloud/docs/organization/quickstart) to operate under.",

	"storage_endpoint":        storageconfig.EndpointDescription,
	"storage_access_key":      storageconfig.AccessKeyDescription,
	"storage_secret_key":      storageconfig.SecretKeyDescription,
	"shared_credentials_file": storageconfig.SharedCredentialsFileDescription,
	"profile":                 storageconfig.ProfileDescription,
	"ymq_endpoint":            messagequeueconfig.EndpointDescription,
	"ymq_access_key":          messagequeueconfig.AccessKeyDescription,
	"ymq_secret_key":          messagequeueconfig.SecretKeyDescription,
	"datalens_endpoint":       datalensconfig.EndpointDescription,
	"yq_endpoint":             yqconfig.EndpointDescription,
}

package pluginsdk

import (
	"context"
	"errors"

	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/sdkcommon/s3"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func GetS3ClientByKeys(ctx context.Context, accessKey, secretKey string, c *providerconfig.Config) (*s3.Client, error) {
	return c.GetS3Client(ctx, accessKey, secretKey)
}

func getS3Client(ctx context.Context, d *schema.ResourceData, c *providerconfig.Config) (*s3.Client, error) {
	accessKey, secretKey, err := getS3Keys(d)
	if err != nil {
		return nil, err
	}
	return GetS3ClientByKeys(ctx, accessKey, secretKey, c)
}

func getS3Keys(b *schema.ResourceData) (accessKey, secretKey string, err error) {
	if b == nil {
		return "", "", nil
	}

	var hasAccessKey, hasSecretKey bool
	var v interface{}

	if v, hasAccessKey = b.GetOk("access_key"); hasAccessKey {
		accessKey = v.(string)
	}

	if v, hasSecretKey = b.GetOk("secret_key"); hasSecretKey {
		secretKey = v.(string)
	}

	if hasAccessKey != hasSecretKey || (hasAccessKey && (accessKey == "" || secretKey == "")) {
		return "", "", errors.New("both access and secret keys should be specified")
	}

	return accessKey, secretKey, nil
}

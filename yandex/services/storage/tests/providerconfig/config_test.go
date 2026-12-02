package providerconfig_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
	storageprovider "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/providerconfig"
)

const testConfigEndpoint = "endpoint.secure.me"
const testConfigFolder = "test-folder-id"
const testConfigCloudID = "test-cloud-id"
const testConfigZone = "ru-central1-a"
const testConfigToken = "some_special_secured_token"
const testTerraformVersion = "test-terraform"

func TestConfigInitDefaultS3ClientFromSharedCredentials(t *testing.T) {
	t.Parallel()

	config := providerconfig.Config{
		StorageEndpoint:       storageprovider.DefaultEndpoint,
		SharedCredentialsFile: "testdata/shared-credentials-file",
		Profile:               "prod-profile",
		Endpoint:              testConfigEndpoint,
		FolderID:              testConfigFolder,
		CloudID:               testConfigCloudID,
		Zone:                  testConfigZone,
		Token:                 testConfigToken,
	}

	err := config.InitAndValidate(context.Background(), testTerraformVersion, false)

	if err != nil {
		t.Fatalf("failed to initAndValidate config: \"%v\"", err.Error())
	}
	require.NotNilf(t, config.DefaultS3Client(), "expected defaultS3Client to be initialized")
	credentials, err := config.DefaultS3Client().S3().Config.Credentials.Get()
	require.NoError(t, err)
	assert.Equal(t, "YCAJEv2kbbNCegBdWneshv6Fa", credentials.AccessKeyID)
	assert.Equal(t, "YCMw-QhGTK40ulcCnr1v0EsTOKZwdNv0EsTOKZwdN", credentials.SecretAccessKey)
}

func TestConfigInitDefaultS3Client_PreferAccessKeysFromConfig(t *testing.T) {
	t.Parallel()

	config := providerconfig.Config{
		StorageEndpoint:       storageprovider.DefaultEndpoint,
		StorageAccessKey:      "access-key",
		StorageSecretKey:      "secret-key",
		SharedCredentialsFile: "testdata/shared-credentials-file",
		Profile:               "prod-profile",
		Endpoint:              testConfigEndpoint,
		FolderID:              testConfigFolder,
		CloudID:               testConfigCloudID,
		Zone:                  testConfigZone,
		Token:                 testConfigToken,
	}

	err := config.InitAndValidate(context.Background(), testTerraformVersion, false)

	if err != nil {
		t.Fatalf("failed to initAndValidate config: \"%v\"", err.Error())
	}
	require.NotNilf(t, config.DefaultS3Client(), "expected defaultS3Client to be initialized")
	credentials, err := config.DefaultS3Client().S3().Config.Credentials.Get()
	require.NoError(t, err)
	assert.Equal(t, "access-key", credentials.AccessKeyID)
	assert.Equal(t, "secret-key", credentials.SecretAccessKey)
}

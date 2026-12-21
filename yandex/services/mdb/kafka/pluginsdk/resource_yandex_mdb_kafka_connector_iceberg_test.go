package pluginsdk

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/kafka/v1"
)

func icebergConnectorConfig(storage map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"cluster_id": "cluster-id",
		"name":       "iceberg-connector",
		"connector_config_iceberg_sink": []interface{}{map[string]interface{}{
			"topics": "events.*",
			"metastore_connection": []interface{}{map[string]interface{}{
				"catalog_uri": "thrift://metastore:9083",
				"warehouse":   "s3a://bucket/warehouse",
			}},
			"s3_connection": []interface{}{storage},
			"static_tables": []interface{}{map[string]interface{}{"tables": "db.events"}},
		}},
	}
}

func icebergConnectorPlacementConfig(dedicated bool) []interface{} {
	return []interface{}{map[string]interface{}{"dedicated": dedicated}}
}

func icebergExternalStorage() map[string]interface{} {
	return map[string]interface{}{"external_s3": []interface{}{map[string]interface{}{
		"endpoint":          "https://storage.example.com",
		"access_key_id":     "access-key",
		"secret_access_key": "secret-key",
	}}}
}

func icebergExternalStorageWithoutSecret() map[string]interface{} {
	storage := icebergExternalStorage()
	delete(storage["external_s3"].([]interface{})[0].(map[string]interface{}), "secret_access_key")
	return storage
}

func icebergObjectStorage(bucket, serviceAccount string) map[string]interface{} {
	return map[string]interface{}{"yandex_object_storage": []interface{}{map[string]interface{}{
		"bucket":             bucket,
		"service_account_id": serviceAccount,
	}}}
}

func TestKafkaConnectorPlacement(t *testing.T) {
	resource := ResourceYandexMDBKafkaConnector()
	for _, test := range []struct {
		name      string
		placement []interface{}
		expected  *kafka.ConnectorPlacement
	}{
		{name: "omitted"},
		{name: "explicit broker", placement: icebergConnectorPlacementConfig(false)},
		{name: "dedicated", placement: icebergConnectorPlacementConfig(true), expected: &kafka.ConnectorPlacement{Dedicated: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := icebergConnectorConfig(icebergExternalStorage())
			if test.placement != nil {
				raw["placement"] = test.placement
			}
			data := schema.TestResourceDataRaw(t, resource.Schema, raw)
			spec, err := BuildKafkaConnectorSpec(data)
			require.NoError(t, err)
			assert.Equal(t, test.expected, spec.GetPlacement())
			assert.Equal(t, "secret-key", spec.GetConnectorConfigIcebergSink().GetS3Connection().GetExternalS3().GetSecretAccessKey())
		})
	}
	assert.Nil(t, flattenKafkaConnectorPlacement(nil))
	assert.Nil(t, flattenKafkaConnectorPlacement(&kafka.ConnectorPlacement{Dedicated: false}))
	assert.Equal(t, []map[string]interface{}{{"dedicated": true}}, flattenKafkaConnectorPlacement(&kafka.ConnectorPlacement{Dedicated: true}))
}

func TestKafkaConnectorPlacementPlan(t *testing.T) {
	for _, test := range []struct {
		name        string
		before      []interface{}
		after       []interface{}
		requiresNew bool
	}{
		{name: "existing broker omitted"},
		{name: "explicit false after normalized read", after: icebergConnectorPlacementConfig(false)},
		{name: "remove explicit false", before: icebergConnectorPlacementConfig(false)},
		{name: "explicit false unchanged", before: icebergConnectorPlacementConfig(false), after: icebergConnectorPlacementConfig(false)},
		{name: "broker to dedicated", after: icebergConnectorPlacementConfig(true), requiresNew: true},
		{name: "explicit broker to dedicated", before: icebergConnectorPlacementConfig(false), after: icebergConnectorPlacementConfig(true), requiresNew: true},
		{name: "dedicated to explicit broker", before: icebergConnectorPlacementConfig(true), after: icebergConnectorPlacementConfig(false), requiresNew: true},
		{name: "dedicated to omitted", before: icebergConnectorPlacementConfig(true), requiresNew: true},
		{name: "dedicated unchanged", before: icebergConnectorPlacementConfig(true), after: icebergConnectorPlacementConfig(true)},
	} {
		t.Run(test.name, func(t *testing.T) {
			resource := ResourceYandexMDBKafkaConnector()
			before := icebergConnectorConfig(icebergExternalStorage())
			if test.before != nil {
				before["placement"] = test.before
			}
			data := schema.TestResourceDataRaw(t, resource.Schema, before)
			data.SetId("cluster-id:iceberg-connector")
			after := icebergConnectorConfig(icebergExternalStorage())
			if test.after != nil {
				after["placement"] = test.after
			}
			diff, err := resource.Diff(context.Background(), data.State(), terraform.NewResourceConfigRaw(after), nil)
			require.NoError(t, err)
			if test.requiresNew {
				require.NotNil(t, diff)
				assert.True(t, diff.RequiresNew(), "%+v", diff.Attributes)
			} else if diff != nil {
				assert.False(t, diff.RequiresNew(), "%+v", diff.Attributes)
				for key := range diff.Attributes {
					assert.False(t, strings.HasPrefix(key, "placement."), "unexpected placement diff: %s", key)
				}
			}
		})
	}
}

func TestKafkaConnectorPlacementUnknownPlan(t *testing.T) {
	resource := ResourceYandexMDBKafkaConnector()
	before := icebergConnectorConfig(icebergExternalStorage())
	data := schema.TestResourceDataRaw(t, resource.Schema, before)
	data.SetId("cluster-id:iceberg-connector")
	after := icebergConnectorConfig(icebergExternalStorage())
	// Legacy Terraform SDK representation of a computed value (its
	// hcl2shim.UnknownVariableValue constant is in an internal package).
	after["placement"] = []interface{}{map[string]interface{}{"dedicated": "74D93920-ED26-11E3-AC10-0800200C9A66"}}
	diff, err := resource.Diff(context.Background(), data.State(), terraform.NewResourceConfigRaw(after), nil)
	require.NoError(t, err)
	require.NotNil(t, diff)
	assert.True(t, diff.RequiresNew(), "%+v", diff.Attributes)
}

func TestKafkaConnectorIcebergObjectStorage(t *testing.T) {
	resource := ResourceYandexMDBKafkaConnector()
	raw := icebergConnectorConfig(icebergObjectStorage("bucket", "service-account"))
	raw["placement"] = icebergConnectorPlacementConfig(true)
	data := schema.TestResourceDataRaw(t, resource.Schema, raw)
	spec, err := BuildKafkaConnectorSpec(data)
	require.NoError(t, err)
	assert.True(t, spec.GetPlacement().GetDedicated())
	storage := spec.GetConnectorConfigIcebergSink().GetS3Connection()
	assert.Equal(t, &kafka.YandexObjectStorageIcebergStorageSpec{Bucket: "bucket", ServiceAccountId: "service-account"}, storage.GetYandexObjectStorage())
	assert.Nil(t, storage.GetExternalS3())
	update, err := BuildKafkaConnectorUpdateSpec(data)
	require.NoError(t, err)
	assert.Equal(t, storage, update.GetConnectorConfigIcebergSink().GetS3Connection())
}

func TestKafkaConnectorIcebergStorageValidation(t *testing.T) {
	both := icebergExternalStorage()
	both["yandex_object_storage"] = icebergObjectStorage("bucket", "service-account")["yandex_object_storage"]
	for _, storage := range []map[string]interface{}{{}, both} {
		resource := ResourceYandexMDBKafkaConnector()
		raw := icebergConnectorConfig(storage)
		data := schema.TestResourceDataRaw(t, resource.Schema, raw)
		_, err := BuildKafkaConnectorSpec(data)
		assert.ErrorContains(t, err, "exactly one")
		_, err = BuildKafkaConnectorUpdateSpec(data)
		assert.ErrorContains(t, err, "exactly one")
		_, err = resource.Diff(context.Background(), nil, terraform.NewResourceConfigRaw(raw), nil)
		assert.ErrorContains(t, err, "exactly one")
	}
	resource := ResourceYandexMDBKafkaConnector()
	raw := icebergConnectorConfig(icebergObjectStorage("bucket", "sa"))
	data := schema.TestResourceDataRaw(t, resource.Schema, raw)
	_, err := BuildKafkaConnectorSpec(data)
	assert.ErrorContains(t, err, "requires dedicated placement")
	_, err = resource.Diff(context.Background(), nil, terraform.NewResourceConfigRaw(raw), nil)
	assert.ErrorContains(t, err, "requires dedicated placement")
}

func TestKafkaConnectorIcebergUnknownStoragePlan(t *testing.T) {
	resource := ResourceYandexMDBKafkaConnector()
	raw := icebergConnectorConfig(icebergObjectStorage("bucket", "sa"))
	raw["placement"] = icebergConnectorPlacementConfig(true)
	iceberg := raw["connector_config_iceberg_sink"].([]interface{})[0].(map[string]interface{})
	// Legacy Terraform SDK representation of a computed list, as produced
	// by a dynamic s3_connection block whose for_each is not known at plan time.
	iceberg["s3_connection"] = []interface{}{"74D93920-ED26-11E3-AC10-0800200C9A66"}
	_, err := resource.Diff(context.Background(), nil, terraform.NewResourceConfigRaw(raw), nil)
	require.NoError(t, err)
}

func TestKafkaConnectorIcebergUnknownServiceAccountPlan(t *testing.T) {
	// The ID of a service account created in the same apply is not known at plan time.
	const unknown = "74D93920-ED26-11E3-AC10-0800200C9A66"
	const serviceAccountPath = icebergS3ConnectionKey + "yandex_object_storage.0.service_account_id"
	resource := ResourceYandexMDBKafkaConnector()
	raw := icebergConnectorConfig(icebergObjectStorage("bucket", unknown))
	raw["placement"] = icebergConnectorPlacementConfig(true)

	diff, err := resource.Diff(context.Background(), nil, terraform.NewResourceConfigRaw(raw), nil)
	require.NoError(t, err)
	require.NotNil(t, diff)
	require.Contains(t, diff.Attributes, serviceAccountPath)
	assert.True(t, diff.Attributes[serviceAccountPath].NewComputed)
}

func TestKafkaConnectorIcebergStorageUpdatePaths(t *testing.T) {
	const prefix = "connector_spec.connector_config_iceberg_sink.s3_connection."
	for _, test := range []struct {
		name   string
		before map[string]interface{}
		after  map[string]interface{}
		paths  []string
		other  bool
	}{
		{
			name: "external to object storage", before: icebergExternalStorage(), after: icebergObjectStorage("new-bucket", "new-sa"),
			paths: []string{"yandex_object_storage.bucket", "yandex_object_storage.service_account_id"},
		},
		{
			name: "object storage to external", before: icebergObjectStorage("bucket", "sa"), after: icebergExternalStorage(),
			paths: []string{"external_s3.endpoint", "external_s3.access_key_id", "external_s3.secret_access_key", "external_s3.region"},
		},
		{
			name: "update bucket", before: icebergObjectStorage("bucket", "sa"), after: icebergObjectStorage("new-bucket", "sa"),
			paths: []string{"yandex_object_storage.bucket"},
		},
		{
			name: "update service account", before: icebergObjectStorage("bucket", "sa"), after: icebergObjectStorage("bucket", "new-sa"),
			paths: []string{"yandex_object_storage.service_account_id"},
		},
		{
			name: "unrelated update", before: icebergObjectStorage("bucket", "sa"), after: icebergObjectStorage("bucket", "sa"), other: true,
		},
		{
			name: "unrelated update of imported external storage", before: icebergExternalStorageWithoutSecret(), after: icebergExternalStorageWithoutSecret(), other: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			resource := ResourceYandexMDBKafkaConnector()
			before := icebergConnectorConfig(test.before)
			before["placement"] = icebergConnectorPlacementConfig(true)
			data := schema.TestResourceDataRaw(t, resource.Schema, before)
			data.SetId("cluster-id:iceberg-connector")
			after := icebergConnectorConfig(test.after)
			after["placement"] = icebergConnectorPlacementConfig(true)
			if test.other {
				after["tasks_max"] = 2
			}
			diff, err := resource.Diff(context.Background(), data.State(), terraform.NewResourceConfigRaw(after), nil)
			require.NoError(t, err)
			require.NotNil(t, diff)
			assert.False(t, diff.RequiresNew(), "%+v", diff.Attributes)
			updatedData, err := schema.InternalMap(resource.Schema).Data(data.State(), diff)
			require.NoError(t, err)
			paths := kafkaConnectorUpdatePaths(updatedData)
			var s3Paths []string
			for _, path := range paths {
				if strings.HasPrefix(path, prefix) {
					s3Paths = append(s3Paths, strings.TrimPrefix(path, prefix))
				}
			}
			assert.ElementsMatch(t, test.paths, s3Paths)
			update, err := BuildKafkaConnectorUpdateSpec(updatedData)
			require.NoError(t, err)
			storage := update.GetConnectorConfigIcebergSink().GetS3Connection()
			if _, ok := test.after["external_s3"]; ok {
				assert.NotNil(t, storage.GetExternalS3())
				assert.Nil(t, storage.GetYandexObjectStorage())
			} else {
				assert.NotNil(t, storage.GetYandexObjectStorage())
				assert.Nil(t, storage.GetExternalS3())
			}
		})
	}
}

func TestKafkaConnectorIcebergStorageSwitchRequiresExternalCredentials(t *testing.T) {
	resource := ResourceYandexMDBKafkaConnector()
	before := icebergConnectorConfig(icebergObjectStorage("bucket", "sa"))
	before["placement"] = icebergConnectorPlacementConfig(true)
	data := schema.TestResourceDataRaw(t, resource.Schema, before)
	data.SetId("cluster-id:iceberg-connector")
	after := icebergConnectorConfig(icebergExternalStorageWithoutSecret())
	after["placement"] = icebergConnectorPlacementConfig(true)
	diff, err := resource.Diff(context.Background(), data.State(), terraform.NewResourceConfigRaw(after), nil)
	require.NoError(t, err)
	updatedData, err := schema.InternalMap(resource.Schema).Data(data.State(), diff)
	require.NoError(t, err)
	_, err = BuildKafkaConnectorUpdateSpec(updatedData)
	assert.ErrorContains(t, err, "external_s3.secret_access_key must be specified")
}

func TestKafkaConnectorIcebergStorageReadState(t *testing.T) {
	resource := ResourceYandexMDBKafkaConnector()
	data := schema.TestResourceDataRaw(t, resource.Schema, icebergConnectorConfig(icebergExternalStorage()))
	external := &kafka.ConnectorConfigIcebergSink{
		MetastoreConnection: &kafka.MetastoreConnection{CatalogUri: "thrift://metastore:9083", Warehouse: "s3a://bucket/warehouse"},
		S3Connection: &kafka.IcebergS3Connection{
			Storage: &kafka.IcebergS3Connection_ExternalS3{ExternalS3: &kafka.ExternalIcebergS3Storage{
				Endpoint: "https://storage.example.com", AccessKeyId: "access-key",
			}},
		},
	}
	flattened, err := flattenKafkaConnectorIcebergSink(external, data)
	require.NoError(t, err)
	require.NoError(t, data.Set("connector_config_iceberg_sink", flattened))
	assert.Equal(t, "secret-key", data.Get(icebergS3ConnectionKey+"external_s3.0.secret_access_key"))
	objectStorage := &kafka.IcebergS3Connection{
		Storage: &kafka.IcebergS3Connection_YandexObjectStorage{YandexObjectStorage: &kafka.YandexObjectStorageIcebergStorage{
			Bucket: "bucket", ServiceAccountId: "sa",
		}},
	}
	external.S3Connection = objectStorage
	flattened, err = flattenKafkaConnectorIcebergSink(external, data)
	require.NoError(t, err)
	require.NoError(t, data.Set("connector_config_iceberg_sink", flattened))
	assert.Equal(t, "sa", data.Get(icebergS3ConnectionKey+"yandex_object_storage.0.service_account_id"))
	assert.Equal(t, "bucket", data.Get(icebergS3ConnectionKey+"yandex_object_storage.0.bucket"))
	_, hasExternal := data.GetOk(icebergS3ConnectionKey + "external_s3")
	assert.False(t, hasExternal)
	require.NoError(t, data.Set("placement", flattenKafkaConnectorPlacement(&kafka.ConnectorPlacement{Dedicated: true})))
	assert.Equal(t, true, data.Get("placement.0.dedicated"))

	dataSource := DataSourceYandexMDBKafkaConnector()
	require.NoError(t, dataSource.InternalValidate(nil, false))
	read := schema.TestResourceDataRaw(t, dataSource.Schema, map[string]interface{}{"cluster_id": "cluster-id", "name": "iceberg-connector"})
	require.NoError(t, read.Set("connector_config_iceberg_sink", flattened))
	require.NoError(t, read.Set("placement", flattenKafkaConnectorPlacement(&kafka.ConnectorPlacement{Dedicated: true})))
	assert.Equal(t, "sa", read.Get(icebergS3ConnectionKey+"yandex_object_storage.0.service_account_id"))
	assert.Equal(t, true, read.Get("placement.0.dedicated"))
}

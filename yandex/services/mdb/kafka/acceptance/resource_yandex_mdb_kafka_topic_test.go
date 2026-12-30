package acceptance

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/kafka/v1"
	kafkasdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/kafka/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	svc_kafka "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/kafka/pluginsdk"
	"google.golang.org/grpc/codes"
)

const (
	kafkaClusterResourceName = "yandex_mdb_kafka_cluster.foo"
)

func TestNoCrashOnNilKafka28TopicConfig(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config":       []interface{}{nil},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", "2.8")
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig:       nil,
	}

	assert.Equal(t, expected, topicSpec)
}

func TestNoCrashOnNilKafka3xTopicConfig(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config":       []interface{}{nil},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", currentDefaultKafkaVersion)
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig:       nil,
	}

	assert.Equal(t, expected, topicSpec)
}

func TestNoCrashOnEmptyKafka28TopicConfig(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config": []interface{}{
			map[string]interface{}{},
		},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", "2.8")
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig:       nil,
	}

	assert.Equal(t, expected, topicSpec)
}

func TestNoCrashOnEmptyKafka3xTopicConfig(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config": []interface{}{
			map[string]interface{}{},
		},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", currentDefaultKafkaVersion)
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig:       nil,
	}

	assert.Equal(t, expected, topicSpec)
}

func TestNoCrashOnNotFulledKafka28TopicConfig(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config": []interface{}{
			map[string]interface{}{
				"cleanup_policy": "CLEANUP_POLICY_COMPACT_AND_DELETE",
			},
		},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", "2.8")
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig: &kafka.TopicSpec_TopicConfig_2_8{
			TopicConfig_2_8: &kafka.TopicConfig2_8{
				CleanupPolicy: kafka.TopicConfig2_8_CLEANUP_POLICY_COMPACT_AND_DELETE,
			},
		},
	}

	assert.Equal(t, expected, topicSpec)
}

func TestNoCrashOnNotFulledKafka3xTopicConfig(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config": []interface{}{
			map[string]interface{}{
				"cleanup_policy": "CLEANUP_POLICY_COMPACT_AND_DELETE",
			},
		},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", currentDefaultKafkaVersion)
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig: &kafka.TopicSpec_TopicConfig_3{
			TopicConfig_3: &kafka.TopicConfig3{
				CleanupPolicy: kafka.TopicConfig3_CLEANUP_POLICY_COMPACT_AND_DELETE,
			},
		},
	}

	assert.Equal(t, expected, topicSpec)
}

func TestBuildKafka28TopicSpec(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config": []interface{}{
			map[string]interface{}{
				"cleanup_policy":        "CLEANUP_POLICY_COMPACT_AND_DELETE",
				"compression_type":      "COMPRESSION_TYPE_ZSTD",
				"min_insync_replicas":   1,
				"delete_retention_ms":   2,
				"file_delete_delay_ms":  3,
				"flush_messages":        4,
				"flush_ms":              5,
				"min_compaction_lag_ms": 6,
				"retention_bytes":       7,
				"retention_ms":          8,
				"segment_bytes":         9,
				"max_message_bytes":     16777216,
			},
		},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", "2.8")
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig: &kafka.TopicSpec_TopicConfig_2_8{
			TopicConfig_2_8: &kafka.TopicConfig2_8{
				CleanupPolicy:      kafka.TopicConfig2_8_CLEANUP_POLICY_COMPACT_AND_DELETE,
				CompressionType:    kafka.CompressionType_COMPRESSION_TYPE_ZSTD,
				MinInsyncReplicas:  &wrappers.Int64Value{Value: int64(1)},
				DeleteRetentionMs:  &wrappers.Int64Value{Value: int64(2)},
				FileDeleteDelayMs:  &wrappers.Int64Value{Value: int64(3)},
				FlushMessages:      &wrappers.Int64Value{Value: int64(4)},
				FlushMs:            &wrappers.Int64Value{Value: int64(5)},
				MinCompactionLagMs: &wrappers.Int64Value{Value: int64(6)},
				RetentionBytes:     &wrappers.Int64Value{Value: int64(7)},
				RetentionMs:        &wrappers.Int64Value{Value: int64(8)},
				SegmentBytes:       &wrappers.Int64Value{Value: int64(9)},
				MaxMessageBytes:    &wrappers.Int64Value{Value: int64(16777216)},
			},
		},
	}

	assert.Equal(t, expected, topicSpec)
}

func TestBuildKafka3xTopicSpec(t *testing.T) {
	raw := map[string]interface{}{
		"name":               "events",
		"partitions":         12,
		"replication_factor": 3,
		"topic_config": []interface{}{
			map[string]interface{}{
				"cleanup_policy":        "CLEANUP_POLICY_COMPACT_AND_DELETE",
				"compression_type":      "COMPRESSION_TYPE_ZSTD",
				"min_insync_replicas":   1,
				"delete_retention_ms":   2,
				"file_delete_delay_ms":  3,
				"flush_messages":        4,
				"flush_ms":              5,
				"min_compaction_lag_ms": 6,
				"retention_bytes":       7,
				"retention_ms":          8,
				"segment_bytes":         9,
				"max_message_bytes":     16777216,
			},
		},
	}
	resourceData := schema.TestResourceDataRaw(t, svc_kafka.ResourceYandexMDBKafkaTopic().Schema, raw)

	topicSpec, err := svc_kafka.BuildKafkaTopicSpec(resourceData, "", currentDefaultKafkaVersion)
	if err != nil {
		require.NoError(t, err)
	}

	expected := &kafka.TopicSpec{
		Name:              "events",
		Partitions:        &wrappers.Int64Value{Value: 12},
		ReplicationFactor: &wrappers.Int64Value{Value: 3},
		TopicConfig: &kafka.TopicSpec_TopicConfig_3{
			TopicConfig_3: &kafka.TopicConfig3{
				CleanupPolicy:      kafka.TopicConfig3_CLEANUP_POLICY_COMPACT_AND_DELETE,
				CompressionType:    kafka.CompressionType_COMPRESSION_TYPE_ZSTD,
				MinInsyncReplicas:  &wrappers.Int64Value{Value: int64(1)},
				DeleteRetentionMs:  &wrappers.Int64Value{Value: int64(2)},
				FileDeleteDelayMs:  &wrappers.Int64Value{Value: int64(3)},
				FlushMessages:      &wrappers.Int64Value{Value: int64(4)},
				FlushMs:            &wrappers.Int64Value{Value: int64(5)},
				MinCompactionLagMs: &wrappers.Int64Value{Value: int64(6)},
				RetentionBytes:     &wrappers.Int64Value{Value: int64(7)},
				RetentionMs:        &wrappers.Int64Value{Value: int64(8)},
				SegmentBytes:       &wrappers.Int64Value{Value: int64(9)},
				MaxMessageBytes:    &wrappers.Int64Value{Value: int64(16777216)},
			},
		},
	}

	assert.Equal(t, expected, topicSpec)
}

func TestAccMDBKafkaTopic(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	clusterName := acctest.RandomWithPrefix("tf-kafka")
	resource.Test(t, resource.TestCase{
		PreCheck:  func() { acceptance.PreCheck(t) },
		Providers: acceptance.PluginSDKProviders(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBKafkaTopicConfigStep1(clusterName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBKafkaTopicHasPartitions("events", 6),
					suite.testAccCheckMDBKafkaTopicHasReplicationFactor("events", 1),
					suite.testAccCheckMDBKafkaTopicHasConfig("events", &kafka.TopicConfig3{
						DeleteRetentionMs: &wrappers.Int64Value{Value: 86400000},
						FlushMs:           &wrappers.Int64Value{Value: 2000},
					}),
					suite.testAccCheckMDBKafkaClusterHasTopic("transactions"),
				),
			},
			mdbKafkaTopicImportStep("yandex_mdb_kafka_topic.events"),
			{
				Config: testAccMDBKafkaTopicConfigStep2(clusterName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBKafkaTopicHasPartitions("events", 12),
					suite.testAccCheckMDBKafkaTopicHasReplicationFactor("events", 1),
					suite.testAccCheckMDBKafkaTopicHasConfig("events", &kafka.TopicConfig3{
						FlushMs:      &wrappers.Int64Value{Value: 4000},
						SegmentBytes: &wrappers.Int64Value{Value: 52428800},
					}),
					suite.testAccCheckMDBKafkaClusterDoesNotHaveTopic("transactions"),
				),
			},
		},
	})
}

func mdbKafkaTopicImportStep(name string) resource.TestStep {
	return resource.TestStep{
		ResourceName:      name,
		ImportState:       true,
		ImportStateVerify: true,
	}
}

func testAccMDBKafkaTopicConfigStep0(name string) string {
	return fmt.Sprintf(kfVPCDependencies+`
resource "yandex_mdb_kafka_cluster" "foo" {
	name        = "%s"
	description = "Kafka Topic Terraform Test"
	environment = "PRODUCTION"
	network_id  = yandex_vpc_network.mdb-kafka-test-net.id
	subnet_ids = [yandex_vpc_subnet.mdb-kafka-test-subnet-d.id]

	config {
	  version          = "%s"
	  brokers_count    = 1
	  zones            = ["ru-central1-d"]
	  kafka {
		resources {
		  resource_preset_id = "s2.micro"
		  disk_type_id       = "network-hdd"
		  disk_size          = 16
		}

		kafka_config {
		  log_segment_bytes = 104857600
		}
	  }
	}
}
`, name, currentDefaultKafkaVersion)
}

func testAccMDBKafkaTopicConfigStep1(name string) string {
	return testAccMDBKafkaTopicConfigStep0(name) + `
resource "yandex_mdb_kafka_topic" events {
  cluster_id         = yandex_mdb_kafka_cluster.foo.id
  name               = "events"
  partitions         = 6
  replication_factor = 1
  topic_config {
    delete_retention_ms = 86400000
    flush_ms            = 2000
  }
}

resource "yandex_mdb_kafka_topic" transactions {
  cluster_id         = yandex_mdb_kafka_cluster.foo.id
  name               = "transactions"
  partitions         = 6
  replication_factor = 1
}
`
}

func testAccMDBKafkaTopicConfigStep2(name string) string {
	return testAccMDBKafkaTopicConfigStep0(name) + `
resource "yandex_mdb_kafka_topic" events {
  cluster_id         = yandex_mdb_kafka_cluster.foo.id
  name               = "events"
  partitions         = 12
  replication_factor = 1
  topic_config {
    flush_ms      = 4000
    segment_bytes = 52428800
  }
}
`
}

func (suite testSuite) testAccLoadKafkaTopic(s *terraform.State, topicName string) (*kafka.Topic, error) {
	rs, ok := s.RootModule().Resources[kafkaClusterResourceName]
	if !ok {
		return nil, fmt.Errorf("resource %q not found", kafkaClusterResourceName)
	}

	if rs.Primary.ID == "" {
		return nil, fmt.Errorf("no ID is set")
	}

	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return nil, configErr
	}

	return kafkasdk.NewTopicClient(config.SDK).Get(context.Background(), &kafka.GetTopicRequest{
		ClusterId: rs.Primary.ID,
		TopicName: topicName,
	})
}

func (suite testSuite) testAccCheckMDBKafkaClusterDoesNotHaveTopic(topicName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, err := suite.testAccLoadKafkaTopic(s, topicName)
		if err == nil {
			return fmt.Errorf("expected topic %q to be absent but it exists", topicName)
		}
		if !sdkcommon.IsStatusWithCode(err, codes.NotFound) {
			return err
		}
		return nil
	}
}

func (suite testSuite) testAccCheckMDBKafkaClusterHasTopic(topicName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, err := suite.testAccLoadKafkaTopic(s, topicName)
		return err
	}
}

func (suite testSuite) testAccCheckMDBKafkaTopicHasPartitions(topicName string, partitions int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		topic, err := suite.testAccLoadKafkaTopic(s, topicName)
		if err != nil {
			return err
		}
		v := topic.GetPartitions().GetValue()
		if v != partitions {
			return fmt.Errorf("topic %v has %v partitions, expected: %v", topicName, v, partitions)
		}
		return nil
	}
}

func (suite testSuite) testAccCheckMDBKafkaTopicHasReplicationFactor(topicName string, replicas int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		topic, err := suite.testAccLoadKafkaTopic(s, topicName)
		if err != nil {
			return err
		}
		v := topic.GetReplicationFactor().GetValue()
		if v != replicas {
			return fmt.Errorf("topic %v has replication factor %v, expected: %v", topicName, v, replicas)
		}
		return nil
	}
}

func (suite testSuite) testAccCheckMDBKafkaTopicHasConfig(topicName string, topicConfig *kafka.TopicConfig3) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		topic, err := suite.testAccLoadKafkaTopic(s, topicName)
		if err != nil {
			return err
		}
		actualTopicConfig := topic.GetTopicConfig_3()
		if !reflect.DeepEqual(topicConfig, actualTopicConfig) {
			return fmt.Errorf("topic %q has config %v, expected: %v", topicName, actualTopicConfig, topicConfig)
		}
		return nil
	}
}

package pluginsdk

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKafkaTopicUpdateMaskOrder(t *testing.T) {
	topic := map[string]any{
		"partitions":   2,
		"topic_config": []any{map[string]any{"segment_bytes": 1024, "flush_ms": 2000}},
	}
	require.Equal(t, []string{
		"topic_spec.partitions",
		"topic_spec.topic_config_3.flush_ms",
		"topic_spec.topic_config_3.segment_bytes",
	}, kafkaTopicUpdateMask(nil, topic, "3"))
}

// Package mocks preserves the original import path for Kafka mocks.
// Deprecated: use yandex/services/mdb/kafka/mocks.
package mocks

import (
	"github.com/golang/mock/gomock"
	kafkamocks "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/kafka/mocks"
)

type MockKafkaTopicModifier = kafkamocks.MockKafkaTopicModifier
type MockKafkaTopicModifierMockRecorder = kafkamocks.MockKafkaTopicModifierMockRecorder

func NewMockKafkaTopicModifier(ctrl *gomock.Controller) *MockKafkaTopicModifier {
	return kafkamocks.NewMockKafkaTopicModifier(ctrl)
}

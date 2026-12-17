package kafka

import (
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

func NewProducerClient(brokers []string, requestTimeout time.Duration) (*kgo.Client, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.DialTimeout(requestTimeout),
		kgo.ProduceRequestTimeout(requestTimeout),
		kgo.RequestTimeoutOverhead(requestTimeout),
		kgo.RecordDeliveryTimeout(requestTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("create Kafka producer client: %w", err)
	}

	return client, nil
}

func NewConsumerClient(
	brokers []string,
	topic string,
	group string,
	config ConsumerConfig,
) (*kgo.Client, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	rebalanceTimeout := time.Duration(config.BatchSize)*config.MessageTimeout + config.RequestTimeout

	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.DialTimeout(config.RequestTimeout),
		kgo.RequestTimeoutOverhead(config.RequestTimeout),
		kgo.RetryTimeout(config.RequestTimeout),
		kgo.RebalanceTimeout(rebalanceTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("create Kafka consumer client: %w", err)
	}

	return client, nil
}

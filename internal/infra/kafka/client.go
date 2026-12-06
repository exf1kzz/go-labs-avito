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

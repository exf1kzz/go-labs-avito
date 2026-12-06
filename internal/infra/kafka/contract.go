package kafka

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=kafka_test
type producerClient interface {
	TryProduce(context.Context, *kgo.Record, func(*kgo.Record, error))
}

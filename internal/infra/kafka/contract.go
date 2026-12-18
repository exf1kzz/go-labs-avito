package kafka

import (
	"context"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=kafka_test
type producerClient interface {
	TryProduce(context.Context, *kgo.Record, func(*kgo.Record, error))
}

type consumerClient interface {
	PollRecords(ctx context.Context, maxRecords int) kgo.Fetches
	CommitRecords(ctx context.Context, records ...*kgo.Record) error
	SetOffsets(offsets map[string]map[int32]kgo.EpochOffset)
	AllowRebalance()
}

type messageHandler interface {
	Handle(ctx context.Context, record *kgo.Record) error
}

type lagClient interface {
	Lag(ctx context.Context, groups ...string) (kadm.DescribedGroupLags, error)
}

type recordPublisher interface {
	Publish(context.Context, *kgo.Record) error
}

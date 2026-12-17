package kafka

import (
	"context"
	"fmt"
)

type LagReader struct {
	client lagClient
	group  string
	topic  string
}

func NewLagReader(client lagClient, group, topic string) *LagReader {
	return &LagReader{
		client: client,
		group:  group,
		topic:  topic,
	}
}

func (r *LagReader) Lag(ctx context.Context) (int64, error) {
	groups, err := r.client.Lag(ctx, r.group)
	if err != nil {
		return 0, fmt.Errorf("fetch consumer lag: %w", err)
	}

	group, ok := groups[r.group]
	if !ok {
		return 0, fmt.Errorf("consumer group %q is missing from lag response", r.group)
	}

	if err := group.Error(); err != nil {
		return 0, fmt.Errorf("fetch group offsets: %w", err)
	}

	partitions, ok := group.Lag[r.topic]
	if !ok {
		return 0, fmt.Errorf("topic %q is missing from group lag", r.topic)
	}

	var total int64
	for partition, lag := range partitions {
		if lag.Err != nil {
			return 0, fmt.Errorf("fetch partition %d lag: %w", partition, lag.Err)
		}

		total += lag.Lag
	}

	return total, nil
}

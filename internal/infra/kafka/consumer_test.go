package kafka_test

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
)

const commandsTopic = "trip.commands.v1"

func TestConsumerRun(t *testing.T) {
	tests := []struct {
		name        string
		handleErr   error
		commitErr   error
		stop        bool
		resetOffset int64
	}{
		{name: "messages processed in order"},
		{
			name:        "handler failed",
			handleErr:   assert.AnError,
			resetOffset: 10,
		},
		{
			name:        "commit failed",
			commitErr:   assert.AnError,
			resetOffset: 10,
		},
		{
			name:        "shutdown finishes current message",
			stop:        true,
			resetOffset: 11,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			ctrl := gomock.NewController(t)
			client := NewMockconsumerClient(ctrl)
			handler := NewMockmessageHandler(ctrl)

			records := []*kgo.Record{
				{Topic: commandsTopic, Partition: 0, Offset: 10, LeaderEpoch: 1},
				{Topic: commandsTopic, Partition: 0, Offset: 11, LeaderEpoch: 1},
			}

			fetches := kgo.Fetches{{
				Topics: []kgo.FetchTopic{{
					Topic: commandsTopic,
					Partitions: []kgo.FetchPartition{{
						Partition: 0,
						Records:   records,
					}},
				}},
			}}

			client.EXPECT().PollRecords(gomock.Any(), 2).Return(fetches)
			client.EXPECT().AllowRebalance().MinTimes(1)

			calls := []any{
				handler.EXPECT().
					Handle(gomock.Any(), records[0]).
					DoAndReturn(func(messageCtx context.Context, _ *kgo.Record) error {
						if tt.stop {
							cancel()
							assert.NoError(t, messageCtx.Err())
						}
						return tt.handleErr
					}),
			}

			if tt.handleErr == nil {
				calls = append(calls,
					client.EXPECT().CommitRecords(gomock.Any(), records[0]).Return(tt.commitErr),
				)
			}

			if tt.resetOffset == 0 {
				calls = append(calls,
					handler.EXPECT().Handle(gomock.Any(), records[1]).Return(nil),
					client.EXPECT().
						CommitRecords(gomock.Any(), records[1]).
						DoAndReturn(func(context.Context, ...*kgo.Record) error {
							cancel()
							return nil
						}),
				)
			} else {
				calls = append(calls,
					client.EXPECT().
						SetOffsets(map[string]map[int32]kgo.EpochOffset{
							commandsTopic: {
								0: {Epoch: 1, Offset: tt.resetOffset},
							},
						}).
						Do(func(map[string]map[int32]kgo.EpochOffset) {
							cancel()
						}),
				)
			}

			gomock.InOrder(calls...)

			consumer, err := kafka.NewConsumer(
				client,
				handler,
				kafka.ConsumerConfig{
					Workers:        2,
					BatchSize:      2,
					MessageTimeout: 5 * time.Second,
					RequestTimeout: time.Second,
				},
				slog.New(slog.NewJSONHandler(io.Discard, nil)),
			)
			require.NoError(t, err)

			consumer.Run(ctx)
		})
	}
}

func TestConsumerPartitionsRunConcurrently(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	gateCtx, release := context.WithCancel(ctx)
	defer release()

	ctrl := gomock.NewController(t)
	client := NewMockconsumerClient(ctrl)
	handler := NewMockmessageHandler(ctrl)

	fetches := kgo.Fetches{{
		Topics: []kgo.FetchTopic{{Topic: commandsTopic}},
	}}
	for partition := range int32(2) {
		record := &kgo.Record{
			Topic:     commandsTopic,
			Partition: partition,
		}

		fetches[0].Topics[0].Partitions = append(
			fetches[0].Topics[0].Partitions,
			kgo.FetchPartition{
				Partition: partition,
				Records:   []*kgo.Record{record},
			},
		)
	}

	client.EXPECT().PollRecords(gomock.Any(), 2).Return(fetches)
	client.EXPECT().AllowRebalance().MinTimes(1)

	entered := make(chan struct{}, 2)
	handler.EXPECT().
		Handle(gomock.Any(), gomock.Any()).
		Times(2).
		DoAndReturn(func(messageCtx context.Context, _ *kgo.Record) error {
			entered <- struct{}{}

			select {
			case <-gateCtx.Done():
				return nil
			case <-messageCtx.Done():
				return messageCtx.Err()
			}
		})

	var committed atomic.Int32
	client.EXPECT().
		CommitRecords(gomock.Any(), gomock.Any()).
		Times(2).
		DoAndReturn(func(context.Context, ...*kgo.Record) error {
			if committed.Add(1) == 2 {
				cancel()
			}
			return nil
		})

	consumer, err := kafka.NewConsumer(
		client,
		handler,
		kafka.ConsumerConfig{
			Workers:        2,
			BatchSize:      2,
			MessageTimeout: 5 * time.Second,
			RequestTimeout: time.Second,
		},
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
	)
	require.NoError(t, err)

	done := make(chan struct{})
	go func() {
		defer close(done)
		consumer.Run(ctx)
	}()

	for range 2 {
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal("partitions did not start concurrently")
		}
	}
	release()

	select {
	case <-done:
	case <-ctx.Done():
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("consumer did not stop")
		}
	}
}

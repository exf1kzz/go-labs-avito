package kafka_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

func TestRetryingProducerPublish(t *testing.T) {
	tests := []struct {
		name        string
		firstErr    error
		wantRetry   bool
		wantErr     error
		wantElapsed time.Duration
	}{
		{
			name:        "temporary error then success",
			firstErr:    kerr.BrokerNotAvailable,
			wantRetry:   true,
			wantElapsed: 100 * time.Millisecond,
		},
		{
			name:     "permanent error",
			firstErr: kerr.TopicAuthorizationFailed,
			wantErr:  kerr.TopicAuthorizationFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				next := NewMockrecordPublisher(gomock.NewController(t))

				first := next.EXPECT().Publish(gomock.Any(), gomock.Any()).Return(tt.firstErr)

				if tt.wantRetry {
					next.EXPECT().Publish(gomock.Any(), gomock.Any()).After(first).Return(nil)
				}

				backoff, err := retry.NewBackoff(retry.BackoffConfig{
					Initial:    100 * time.Millisecond,
					Max:        time.Second,
					Multiplier: 2,
					Jitter:     0,
				})
				require.NoError(t, err)

				retrier, err := retry.New(
					3,
					backoff,
					kafka.ClassifyPublishError,
				)
				require.NoError(t, err)

				producer := kafka.NewRetryingProducer(
					next,
					retrier,
					3*time.Second,
				)

				started := time.Now()

				err = producer.Publish(t.Context(), &kgo.Record{
					Topic: testEventsTopic,
					Value: []byte("event"),
				})

				if tt.wantErr == nil {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, tt.wantErr)
				}

				assert.Equal(t, tt.wantElapsed, time.Since(started))
			})
		})
	}
}

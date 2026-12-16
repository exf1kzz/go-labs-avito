package kafka_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
)

func TestClassifyPublishError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"broker unavailable", kerr.BrokerNotAvailable, true},
		{"request timeout", kerr.RequestTimedOut, true},
		{"record timeout", kgo.ErrRecordTimeout, true},
		{"buffer full", kgo.ErrMaxBuffered, true},
		{"context timeout", context.DeadlineExceeded, true},
		{"wrapped error", fmt.Errorf("publish: %w", kerr.BrokerNotAvailable), true},
		{"authorization failed", kerr.TopicAuthorizationFailed, false},
		{"message too large", kerr.MessageTooLarge, false},
		{"canceled", context.Canceled, false},
		{"unknown error", errors.New("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, kafka.ClassifyPublishError(tt.err).Retry)
		})
	}
}

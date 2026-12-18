package kafka

import (
	"context"
	"errors"
	"net"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

func ClassifyPublishError(err error) retry.Decision {
	if err == nil || errors.Is(err, context.Canceled) {
		return retry.Decision{}
	}

	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, kgo.ErrRecordTimeout) || errors.Is(err, kgo.ErrMaxBuffered) {
		return retry.Decision{Retry: true}
	}

	var networkErr net.Error
	if errors.As(err, &networkErr) && networkErr.Timeout() {
		return retry.Decision{Retry: true}
	}

	return retry.Decision{Retry: kerr.IsRetriable(err)}
}

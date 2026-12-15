package push

import (
	"context"
	"errors"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

func ClassifyError(err error) retry.Decision {
	if err == nil || errors.Is(err, context.Canceled) {
		return retry.Decision{}
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return retry.Decision{Retry: true}
	}

	s, ok := status.FromError(err)
	if !ok {
		return retry.Decision{}
	}

	switch s.Code() {
	case codes.Unavailable, codes.DeadlineExceeded:
		return retry.Decision{Retry: true}
	case codes.ResourceExhausted:
		decision := retry.Decision{Retry: true}

		for _, detail := range s.Details() {
			info, ok := detail.(*errdetails.RetryInfo)
			if !ok {
				continue
			}

			delay := info.GetRetryDelay()
			if delay == nil || delay.CheckValid() != nil {
				continue
			}

			value := delay.AsDuration()
			if value < 0 {
				continue
			}

			decision.RetryAfter = &value
			break
		}

		return decision
	default:
		return retry.Decision{}
	}
}

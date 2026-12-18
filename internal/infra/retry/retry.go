package retry

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"
)

type Decision struct {
	Retry      bool
	RetryAfter *time.Duration
}

type Classifier func(error) Decision

type Retrier struct {
	maxAttempts int
	backoff     *Backoff
	classify    Classifier
}

func New(maxAttempts int, backoff *Backoff, classify Classifier) (*Retrier, error) {
	if maxAttempts <= 0 {
		return nil, fmt.Errorf("retry max attempts must be positive")
	}
	if backoff == nil {
		return nil, fmt.Errorf("retry backoff must not be nil")
	}
	if classify == nil {
		return nil, fmt.Errorf("retry classifier must not be nil")
	}

	return &Retrier{
		maxAttempts: maxAttempts,
		backoff:     backoff,
		classify:    classify,
	}, nil
}

func (r *Retrier) Do(ctx context.Context, operation func(context.Context) error) error {
	if operation == nil {
		return fmt.Errorf("retry operation must not be nil")
	}

	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		err := operation(ctx)
		if err == nil {
			return nil
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		if attempt >= r.maxAttempts-1 {
			return err
		}

		decision := r.classify(err)
		if !decision.Retry {
			return err
		}

		var delay time.Duration
		if decision.RetryAfter != nil {
			delay = *decision.RetryAfter
			if delay < 0 {
				return fmt.Errorf("retry delay must not be negative: %w", err)
			}
		} else {
			delay = r.backoff.Delay(attempt, rand.Float64())
		}

		if err := wait(ctx, delay); err != nil {
			return err
		}
	}
}

func wait(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

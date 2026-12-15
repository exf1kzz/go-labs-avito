package config

import (
	"fmt"
	"strconv"
	"time"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

type PushConfig struct {
	Address        string
	RequestTimeout time.Duration
	TaskTimeout    time.Duration
	MaxAttempts    int
	Backoff        retry.BackoffConfig
}

func loadPushConfig() (PushConfig, error) {
	var cfg PushConfig
	var err error

	cfg.Address, err = requiredString("PUSH_GRPC_ADDR")
	if err != nil {
		return PushConfig{}, err
	}

	cfg.RequestTimeout, err = requiredDuration("PUSH_REQUEST_TIMEOUT")
	if err != nil {
		return PushConfig{}, err
	}

	cfg.TaskTimeout, err = requiredDuration("PUSH_TASK_TIMEOUT")
	if err != nil {
		return PushConfig{}, err
	}

	attempts, err := requiredInt32("PUSH_RETRY_MAX_ATTEMPTS")
	if err != nil {
		return PushConfig{}, err
	}
	if attempts == 0 {
		return PushConfig{}, fmt.Errorf("PUSH_RETRY_MAX_ATTEMPTS must be positive")
	}
	cfg.MaxAttempts = int(attempts)

	cfg.Backoff.Initial, err = requiredDuration("PUSH_BACKOFF_INITIAL")
	if err != nil {
		return PushConfig{}, err
	}

	cfg.Backoff.Max, err = requiredDuration("PUSH_BACKOFF_MAX")
	if err != nil {
		return PushConfig{}, err
	}

	cfg.Backoff.Multiplier, err = requiredFloat64("PUSH_BACKOFF_MULTIPLIER")
	if err != nil {
		return PushConfig{}, err
	}

	cfg.Backoff.Jitter, err = requiredFloat64("PUSH_BACKOFF_JITTER")
	if err != nil {
		return PushConfig{}, err
	}

	if _, err := retry.NewBackoff(cfg.Backoff); err != nil {
		return PushConfig{}, fmt.Errorf("push backoff config: %w", err)
	}

	return cfg, nil
}

func requiredFloat64(name string) (float64, error) {
	value, err := requiredString(name)
	if err != nil {
		return 0, err
	}

	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid number %q: %w", name, value, err)
	}

	return number, nil
}

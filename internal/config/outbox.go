package config

import (
	"fmt"
	"time"
)

type OutboxConfig struct {
	PollInterval time.Duration
	BatchSize    int
}

func loadOutboxConfig() (OutboxConfig, error) {
	var cfg OutboxConfig

	interval, err := requiredDuration("OUTBOX_POLL_INTERVAL")
	if err != nil {
		return OutboxConfig{}, err
	}
	cfg.PollInterval = interval

	size, err := requiredInt32("OUTBOX_BATCH_SIZE")
	if err != nil {
		return OutboxConfig{}, err
	}
	if size == 0 {
		return OutboxConfig{}, fmt.Errorf("OUTBOX_BATCH_SIZE must be positive")
	}
	cfg.BatchSize = int(size)

	return cfg, nil
}

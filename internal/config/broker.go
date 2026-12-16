package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

type BrokerConfig struct {
	Brokers        []string
	RequestTimeout time.Duration
	EventsTopic    string
	Consumer       ConsumerConfig
	PublishTimeout time.Duration
	MaxAttempts    int
	Backoff        retry.BackoffConfig
}

func loadBrokerConfig() (BrokerConfig, error) {
	value, err := requiredString("BROKER_BROKERS")
	if err != nil {
		return BrokerConfig{}, err
	}

	broker := BrokerConfig{
		Brokers: strings.Split(value, ","),
	}
	for i, address := range broker.Brokers {
		broker.Brokers[i] = strings.TrimSpace(address)
		if broker.Brokers[i] == "" {
			return BrokerConfig{}, fmt.Errorf("BROKER_BROKERS contains an empty address")
		}
	}

	broker.RequestTimeout, err = requiredDuration("BROKER_REQUEST_TIMEOUT")
	if err != nil {
		return BrokerConfig{}, err
	}

	broker.EventsTopic, err = requiredString("TRIP_EVENTS_TOPIC")
	if err != nil {
		return BrokerConfig{}, err
	}

	broker.Consumer, err = loadConsumerConfig()
	if err != nil {
		return BrokerConfig{}, err
	}

	broker.PublishTimeout, err = requiredDuration("BROKER_PUBLISH_TIMEOUT")
	if err != nil {
		return BrokerConfig{}, err
	}

	attempts, err := requiredInt32("BROKER_RETRY_MAX_ATTEMPTS")
	if err != nil {
		return BrokerConfig{}, err
	}
	if attempts == 0 {
		return BrokerConfig{}, fmt.Errorf("BROKER_RETRY_MAX_ATTEMPTS must be positive")
	}
	broker.MaxAttempts = int(attempts)

	broker.Backoff.Initial, err = requiredDuration("BROKER_BACKOFF_INITIAL")
	if err != nil {
		return BrokerConfig{}, err
	}

	broker.Backoff.Max, err = requiredDuration("BROKER_BACKOFF_MAX")
	if err != nil {
		return BrokerConfig{}, err
	}

	broker.Backoff.Multiplier, err = requiredFloat64("BROKER_BACKOFF_MULTIPLIER")
	if err != nil {
		return BrokerConfig{}, err
	}

	broker.Backoff.Jitter, err = requiredFloat64("BROKER_BACKOFF_JITTER")
	if err != nil {
		return BrokerConfig{}, err
	}

	if _, err := retry.NewBackoff(broker.Backoff); err != nil {
		return BrokerConfig{}, fmt.Errorf("broker backoff config: %w", err)
	}

	return broker, nil
}

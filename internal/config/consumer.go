package config

import (
	"fmt"
	"time"
)

type ConsumerConfig struct {
	Topic          string
	DLQTopic       string
	Group          string
	Workers        int
	BatchSize      int
	MessageTimeout time.Duration
}

func loadConsumerConfig() (ConsumerConfig, error) {
	var config ConsumerConfig
	var err error

	config.Topic, err = requiredString("TRIP_COMMANDS_TOPIC")
	if err != nil {
		return ConsumerConfig{}, err
	}

	config.DLQTopic, err = requiredString("TRIP_COMMANDS_DLQ_TOPIC")
	if err != nil {
		return ConsumerConfig{}, err
	}

	config.Group, err = requiredString("CONSUMER_GROUP")
	if err != nil {
		return ConsumerConfig{}, err
	}

	workers, err := requiredInt32("CONSUMER_WORKERS")
	if err != nil {
		return ConsumerConfig{}, err
	}
	if workers == 0 {
		return ConsumerConfig{}, fmt.Errorf("CONSUMER_WORKERS must be positive")
	}
	config.Workers = int(workers)

	batchSize, err := requiredInt32("CONSUMER_BATCH_SIZE")
	if err != nil {
		return ConsumerConfig{}, err
	}
	if batchSize == 0 {
		return ConsumerConfig{}, fmt.Errorf("CONSUMER_BATCH_SIZE must be positive")
	}
	config.BatchSize = int(batchSize)

	config.MessageTimeout, err = requiredDuration("CONSUMER_MESSAGE_TIMEOUT")
	if err != nil {
		return ConsumerConfig{}, err
	}

	return config, nil
}

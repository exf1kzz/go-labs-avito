package config

import (
	"fmt"
	"strings"
	"time"
)

type BrokerConfig struct {
	Brokers        []string
	RequestTimeout time.Duration
	EventsTopic    string
	Consumer       ConsumerConfig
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

	return broker, nil
}

package tripevents

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/exf1kzz/go-labs-avito/internal/model"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=tripevents_test
type producer interface {
	Publish(context.Context, *kgo.Record) error
}

type outboxRepository interface {
	Save(context.Context, model.OutboxEvent) error
}

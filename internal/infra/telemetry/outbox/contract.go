package outbox

import (
	"context"

	"github.com/exf1kzz/go-labs-avito/internal/model"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=outbox_test
type pendingRepository interface {
	CountPending(context.Context) (int64, error)
}

type eventPublisher interface {
	Publish(context.Context, model.OutboxEvent) error
}

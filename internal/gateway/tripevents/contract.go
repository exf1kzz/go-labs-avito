package tripevents

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=tripevents_test
type producer interface {
	Publish(context.Context, *kgo.Record) error
}

package telemetry

import "context"

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=telemetry_test
type consumerLagReader interface {
	Lag(ctx context.Context) (int64, error)
}

package finish

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
)

type PublishingUsecase struct {
	next      tripFinisher
	publisher eventPublisher
	logger    *slog.Logger
}

func WithPublishing(
	next tripFinisher,
	publisher eventPublisher,
	logger *slog.Logger,
) *PublishingUsecase {
	return &PublishingUsecase{
		next:      next,
		publisher: publisher,
		logger:    logger,
	}
}

func (u *PublishingUsecase) Execute(ctx context.Context, id uuid.UUID) (domaintrip.Trip, error) {
	trip, err := u.next.Execute(ctx, id)
	if err != nil {
		return trip, err
	}

	if err := u.publisher.PublishTripCompleted(ctx, trip); err != nil {
		u.logger.ErrorContext(ctx, "publish trip completed failed",
			"trip_id", trip.ID.String(),
			"error", err,
		)
	}

	return trip, nil
}

package finish_test

import (
	"bytes"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	finishuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/finish"
)

func TestPublishingKeepsSuccessOnPublishError(t *testing.T) {
	ctrl := gomock.NewController(t)
	finisher := NewMocktripFinisher(ctrl)
	publisher := NewMockeventPublisher(ctrl)
	trip := domaintrip.Trip{ID: uuid.New(), Status: domaintrip.CompletedStatus}

	gomock.InOrder(
		finisher.EXPECT().Execute(gomock.Any(), trip.ID).Return(trip, nil),
		publisher.EXPECT().PublishTripCompleted(gomock.Any(), trip).Return(assert.AnError),
	)

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	usecase := finishuc.WithPublishing(finisher, publisher, logger)

	got, err := usecase.Execute(t.Context(), trip.ID)

	require.NoError(t, err)
	assert.Equal(t, trip, got)
	assert.Contains(t, logs.String(), assert.AnError.Error())
	assert.Contains(t, logs.String(), `"level":"ERROR"`)
}

func TestPublishingSkipsEventOnFinishError(t *testing.T) {
	ctrl := gomock.NewController(t)
	finisher := NewMocktripFinisher(ctrl)
	publisher := NewMockeventPublisher(ctrl)
	id := uuid.New()

	finisher.EXPECT().Execute(gomock.Any(), id).Return(domaintrip.Trip{}, domaintrip.ErrTripCompleted)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	usecase := finishuc.WithPublishing(finisher, publisher, logger)

	_, err := usecase.Execute(t.Context(), id)

	assert.ErrorIs(t, err, domaintrip.ErrTripCompleted)
}

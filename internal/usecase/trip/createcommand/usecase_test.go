package createcommand_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

func TestExecute(t *testing.T) {
	commandID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	trip := domaintrip.Trip{
		ID: uuid.MustParse("00000000-0000-4000-8000-000000000002"),
	}
	input := model.CreateTripInput{Price: 100}

	tests := []struct {
		name      string
		duplicate bool
	}{
		{name: "created"},
		{name: "duplicate", duplicate: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			creator := NewMocktripCreator(ctrl)
			repository := NewMockcommandRepository(ctrl)
			tx := NewMocktxManager(ctrl)

			txCtx, cancel := context.WithCancel(t.Context())
			defer cancel()

			tx.EXPECT().Do(t.Context(), gomock.Any()).DoAndReturn(
				func(_ context.Context, fn func(context.Context) error) error {
					return fn(txCtx)
				},
			)

			check := repository.EXPECT().
				LockAndCheck(txCtx, commandID).
				Return(tt.duplicate, nil)

			want := createcommand.Result{Duplicate: tt.duplicate}
			if !tt.duplicate {
				gomock.InOrder(
					check,
					creator.EXPECT().Execute(txCtx, input).Return(trip, nil),
					repository.EXPECT().Save(txCtx, commandID, trip.ID).Return(nil),
				)
				want.Trip = trip
			}

			got, err := createcommand.New(creator, repository, tx).
				Execute(t.Context(), commandID, input)

			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestExecuteError(t *testing.T) {
	commandID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	trip := domaintrip.Trip{ID: uuid.New()}

	for _, stage := range []string{"check", "create", "save", "commit"} {
		t.Run(stage, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			creator := NewMocktripCreator(ctrl)
			repository := NewMockcommandRepository(ctrl)
			tx := NewMocktxManager(ctrl)

			tx.EXPECT().Do(t.Context(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context) error) error {
					if err := fn(ctx); err != nil {
						return err
					}
					return assert.AnError
				},
			)

			switch stage {
			case "check":
				repository.EXPECT().
					LockAndCheck(t.Context(), commandID).
					Return(false, assert.AnError)

			case "create":
				gomock.InOrder(
					repository.EXPECT().
						LockAndCheck(t.Context(), commandID).Return(false, nil),
					creator.EXPECT().
						Execute(t.Context(), model.CreateTripInput{}).
						Return(domaintrip.Trip{}, assert.AnError),
				)

			default:
				var saveErr error
				if stage == "save" {
					saveErr = assert.AnError
				}

				gomock.InOrder(
					repository.EXPECT().
						LockAndCheck(t.Context(), commandID).Return(false, nil),
					creator.EXPECT().
						Execute(t.Context(), model.CreateTripInput{}).
						Return(trip, nil),
					repository.EXPECT().
						Save(t.Context(), commandID, trip.ID).Return(saveErr),
				)
			}

			got, err := createcommand.New(creator, repository, tx).
				Execute(t.Context(), commandID, model.CreateTripInput{})

			require.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, createcommand.Result{}, got)
		})
	}
}

func TestExecuteEmptyCommandID(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := createcommand.New(
		NewMocktripCreator(ctrl),
		NewMockcommandRepository(ctrl),
		NewMocktxManager(ctrl),
	)

	_, err := uc.Execute(t.Context(), uuid.Nil, model.CreateTripInput{})

	var validationErr *domaintrip.ValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Equal(t, "command_id", validationErr.Field)
}

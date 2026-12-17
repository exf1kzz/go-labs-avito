package domainerror_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/grpc/domainerror"
)

func TestFromNil(t *testing.T) {
	require.NoError(t, domainerror.From(nil))
}

func TestFrom(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantCode    codes.Code
		wantMessage string
	}{
		{
			name: "validation",
			err: &domaintrip.ValidationError{
				Field:  "price",
				Reason: "must not be negative",
			},
			wantCode:    codes.InvalidArgument,
			wantMessage: "price must not be negative",
		},
		{
			name:        "trip not found",
			err:         domaintrip.ErrTripNotFound,
			wantCode:    codes.NotFound,
			wantMessage: "Trip was not found",
		},
		{
			name:        "trip completed",
			err:         domaintrip.ErrTripCompleted,
			wantCode:    codes.FailedPrecondition,
			wantMessage: "Operation is not allowed for a completed trip",
		},
		{
			name:        "driver busy",
			err:         domaintrip.ErrDriverBusy,
			wantCode:    codes.AlreadyExists,
			wantMessage: "Driver already has an active trip",
		},
		{
			name:        "internal error",
			err:         errors.New("secret database detail"),
			wantCode:    codes.Internal,
			wantMessage: "Internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check := func(t *testing.T, input error) {
				t.Helper()

				got := domainerror.From(input)
				require.Error(t, got)

				grpcStatus, ok := status.FromError(got)
				require.True(t, ok)

				assert.Equal(t, tt.wantCode, grpcStatus.Code())
				assert.Equal(t, tt.wantMessage, grpcStatus.Message())
			}

			t.Run("direct", func(t *testing.T) {
				check(t, tt.err)
			})

			t.Run("wrapped", func(t *testing.T) {
				check(t, fmt.Errorf("execute trip operation: %w", tt.err))
			})
		})
	}
}

package push_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/exf1kzz/go-labs-avito/internal/gateway/push"
)

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"unavailable", status.Error(codes.Unavailable, "unavailable"), true},
		{"rate limited", status.Error(codes.ResourceExhausted, "limited"), true},
		{"grpc timeout", status.Error(codes.DeadlineExceeded, "timeout"), true},
		{"context timeout", context.DeadlineExceeded, true},
		{"invalid argument", status.Error(codes.InvalidArgument, "invalid"), false},
		{"grpc canceled", status.Error(codes.Canceled, "canceled"), false},
		{"context canceled", context.Canceled, false},
		{"unknown error", errors.New("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, push.ClassifyError(tt.err).Retry)
		})
	}
}

func TestClassifyErrorRetryInfo(t *testing.T) {
	s, err := status.New(codes.ResourceExhausted, "limited").WithDetails(
		&errdetails.RetryInfo{
			RetryDelay: durationpb.New(3 * time.Second),
		},
	)
	require.NoError(t, err)

	decision := push.ClassifyError(s.Err())

	require.True(t, decision.Retry)
	require.NotNil(t, decision.RetryAfter)
	assert.Equal(t, 3*time.Second, *decision.RetryAfter)
}

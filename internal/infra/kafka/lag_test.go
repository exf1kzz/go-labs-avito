package kafka_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
)

const lagGroup = "trip-service"

func TestLagReader(t *testing.T) {
	tests := []struct {
		name    string
		groups  kadm.DescribedGroupLags
		err     error
		want    int64
		wantErr error
	}{
		{
			name: "sum command partitions",
			groups: kadm.DescribedGroupLags{
				lagGroup: {
					Lag: kadm.GroupLag{
						commandsTopic: {
							0: {Lag: 3},
							1: {Lag: 4},
						},
						"other-topic": {
							0: {Lag: 100},
						},
					},
				},
			},
			want: 7,
		},
		{
			name:    "request failed",
			err:     assert.AnError,
			wantErr: assert.AnError,
		},
		{
			name: "group failed",
			groups: kadm.DescribedGroupLags{
				lagGroup: {FetchErr: assert.AnError},
			},
			wantErr: assert.AnError,
		},
		{
			name: "partition failed",
			groups: kadm.DescribedGroupLags{
				lagGroup: {
					Lag: kadm.GroupLag{
						commandsTopic: {
							0: {Err: assert.AnError},
						},
					},
				},
			},
			wantErr: assert.AnError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewMocklagClient(gomock.NewController(t))
			client.EXPECT().Lag(gomock.Any(), lagGroup).Return(tt.groups, tt.err)

			got, err := kafka.NewLagReader(client, lagGroup, commandsTopic).Lag(t.Context())

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

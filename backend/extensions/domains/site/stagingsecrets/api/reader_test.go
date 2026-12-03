package api_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/read"
)

type source struct {
	read func(context.Context, string) (string, bool, error)
}

func (source) Configured() bool { return true }
func (s source) ReadResource(ctx context.Context, key secrets.Resource) (secrets.Text, error) {
	value, present, err := s.read(ctx, string(key))
	if !present {
		return secrets.Text{State: secrets.Absent}, err
	}
	return secrets.Text{State: secrets.Present, Value: value}, err
}

func TestAlternateReaderPreservesAbsenceAndRequestContext(t *testing.T) {
	for _, tc := range []struct {
		name               string
		present, cancelled bool
	}{
		{"absent", false, false}, {"empty object", true, false}, {"cancelled", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancelled {
				cancel()
			}
			calls := 0
			var provider api.Reader = source{read: func(got context.Context, key string) (string, bool, error) {
				calls++
				if got != ctx || key != "console.staging-backend" {
					t.Fatal("reader lost request or name")
				}
				return "{}", tc.present, got.Err()
			}}
			result, err := read.New("dev", provider).Staging(ctx)
			want := tc.present && !tc.cancelled
			if calls != 1 || (err == nil) != want || (result != nil) != want || len(result) != 0 {
				t.Fatalf("calls=%d present=%t error=%v", calls, result != nil, err)
			}
		})
	}
}

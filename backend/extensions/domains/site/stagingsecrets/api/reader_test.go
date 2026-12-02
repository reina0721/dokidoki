package api_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/read"
)

type source struct {
	read func(context.Context, string) (string, bool, error)
}

func (source) Configured() bool { return true }
func (s source) GetString(ctx context.Context, key string) (string, bool, error) {
	return s.read(ctx, key)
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
				if got != ctx || key != "fixture" {
					t.Fatal("reader lost request or name")
				}
				return "{}", tc.present, got.Err()
			}}
			result, err := read.New("dev", "fixture", provider).Staging(ctx)
			want := tc.present && !tc.cancelled
			if calls != 1 || (err == nil) != want || (result != nil) != want || len(result) != 0 {
				t.Fatalf("calls=%d present=%t error=%v", calls, result != nil, err)
			}
		})
	}
}

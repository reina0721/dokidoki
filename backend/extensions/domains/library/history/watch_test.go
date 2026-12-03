package history

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"testing"
)

type watchSettings map[string]string

func (s watchSettings) Lookup(name string) (string, bool) { v, ok := s[name]; return v, ok }
func TestWatchModeSelectsStrictOrDurableConfirmation(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  WatchMode
	}{{"", "coalesce"}, {"sync", "sync"}, {"coalesce", "coalesce"}} {
		got, err := LoadWatch(t.Context(), watchSettings{"HISTORY_WATCH_MODE": tc.input})
		if got != tc.want || err != nil {
			t.Fatal(tc.input, got, err)
		}
	}
	_, err := LoadWatch(t.Context(), watchSettings{"HISTORY_WATCH_MODE": "invalid-user-supplied-value"})
	var field *config.FieldError
	if !errors.As(err, &field) || field.Field != "HISTORY_WATCH_MODE" || err.Error() != "invalid configuration field HISTORY_WATCH_MODE" {
		t.Fatal("invalid mode accepted or disclosed", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := LoadWatch(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation", err)
	}
}

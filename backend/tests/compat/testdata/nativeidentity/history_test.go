package nativeidentity_test

import (
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history"
)

var _ func(history.WatchInputs) (history.Writers, error) = history.BindWatch

func TestHistoryEmbedding(t *testing.T) {
	bound, err := history.BindWatch(history.WatchInputs{Units: watchSink{}, Mode: "sync"})
	if err != nil || bound.Watch == nil || bound.Merges == nil {
		t.Fatalf("native watch recorder: %v, %v", bound, err)
	}
}

type watchSink struct{}

func (watchSink) Add(host.Unit) error { return nil }

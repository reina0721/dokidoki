package hotcache_test

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
)

func TestLoadNilNamespaceCallsLoaderDirectly(t *testing.T) {
	got, err := hotcache.Load(context.Background(), nil, "k", func(context.Context) (string, int64, time.Duration, error) {
		return "ok", 2, time.Second, nil
	})
	if err != nil || got != "ok" {
		t.Fatalf("got (%q, %v), want (\"ok\", nil)", got, err)
	}
}

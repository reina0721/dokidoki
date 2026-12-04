package feed_test

import (
	"math"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed"
)

func TestBindingRejectsInvalidOffsetsBeforeTheFirstRead(t *testing.T) {
	reader, err := feed.BindPage(feed.PageInputs{})
	if err != nil {
		t.Fatal(err)
	}
	for _, window := range [][2]int64{{0, 10}, {1, 0}, {math.MaxInt64, 2}} {
		if _, err := reader.Page(t.Context(), []string{"actor"}, window[0], window[1]); err == nil {
			t.Fatalf("accepted %#v", window)
		}
	}
}

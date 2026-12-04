package mongo_test

import (
	"math"
	"testing"

	feedmongo "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/adapters/mongo"
)

func TestBindingRejectsInvalidOffsetsBeforeTheFirstRead(t *testing.T) {
	reader, err := feedmongo.Bind(feedmongo.Inputs{Videos: testViews{}, Profiles: testViews{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, window := range [][2]int64{{0, 10}, {1, 0}, {math.MaxInt64, 2}} {
		if _, err := reader.Page(t.Context(), []string{"actor"}, window[0], window[1]); err == nil {
			t.Fatalf("accepted %#v", window)
		}
	}
}

type testViews struct{}

func (testViews) FeedVideoSourceV1() string        { return "video_feed_public_v1" }
func (testViews) CommunityProfileSourceV1() string { return "profile_community_v1" }

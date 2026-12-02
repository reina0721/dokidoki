package api_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
)

func TestProjectedFieldsAreIndependentPerConsumer(t *testing.T) {
	feed, history, err := videos.RegisterProjections()
	if err != nil {
		t.Fatal(err)
	}
	_, source, fields := feed.VideoFeedSource([]string{"a"})
	delete(fields, "duration")
	source[0][0].Key = "$limit"
	delete(history.HistoryLookup(), "$lookup")
	_, freshSource, freshFields := feed.VideoFeedSource(nil)
	if freshFields["duration"] != 1 || freshSource[0][0].Key != "$match" || history.HistoryLookup()["$lookup"] == nil {
		t.Fatal("joined projections leaked mutation between callers")
	}
}

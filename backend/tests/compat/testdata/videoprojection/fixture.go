// Package videoprojection supplies the video-owned history join to repository tests.
package videoprojection

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

func History(t *testing.T) api.HistorySource {
	t.Helper()
	_, source, err := videos.RegisterProjections()
	if err != nil {
		t.Fatal(err)
	}
	return source
}

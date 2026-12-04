package api_test

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
	"reflect"
	"testing"
)

type pageReader func(context.Context, int64, int64, string) ([]api.Message, error)

func (r pageReader) Page(ctx context.Context, id, uid int64, hint string) ([]api.Message, error) {
	return r(ctx, id, uid, hint)
}
func TestViewerPagePreservesRawFacts(t *testing.T) {
	ctx := t.Context()
	rows := []api.Message{{ID: json.RawMessage("9007199254740993"), Text: json.RawMessage("null")}}
	reader := pageReader(func(call context.Context, id, uid int64, hint string) ([]api.Message, error) {
		if call != ctx {
			t.Fatal("request context changed")
		}
		if id != 7 || uid != 2 || hint != "hint" {
			t.Fatal("unexpected viewer selection")
		}
		return rows, nil
	})
	got := (playback.Service{Read: reader}).Danmaku(ctx, 7, 2, "hint")
	if got.Err != nil || !reflect.DeepEqual(got.Rows, rows) {
		t.Fatalf("page facts changed: %+v", got)
	}
}

package api_test

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	"reflect"
	"testing"
)

type pageReader func(context.Context, int64, int64, int64, string, string) ([]api.Comment, int64, error)

func (r pageReader) Page(ctx context.Context, id, page, size int64, uuid, token string) ([]api.Comment, int64, error) {
	return r(ctx, id, page, size, uuid, token)
}
func TestViewerPagePreservesRawFacts(t *testing.T) {
	ctx := t.Context()
	rows := []api.Comment{{ID: json.RawMessage("9007199254740993"), User: json.RawMessage("null")}}
	reader := pageReader(func(call context.Context, id, page, size int64, uuid, token string) ([]api.Comment, int64, error) {
		if call != ctx {
			t.Fatal("request context changed")
		}
		if id != 7 || page != 2 || size != 3 || uuid != "" || token != "" {
			t.Fatal("unexpected anonymous page")
		}
		return rows, 11, nil
	})
	got := (discussion.Service{Read: reader}).Comments(ctx, 7, 2, 3, "partial", "")
	if got.State != discussion.Listed || got.Count != 11 || !reflect.DeepEqual(got.Rows, rows) {
		t.Fatalf("page facts changed: %+v", got)
	}
}

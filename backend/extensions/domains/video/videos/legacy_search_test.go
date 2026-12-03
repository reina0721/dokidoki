package videos

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
)

type embeddedIndexWitness struct {
	ctx     context.Context
	id      int64
	fields  map[string]any
	keyword string
}

func (s *embeddedIndexWitness) Enabled() bool { return true }
func (s *embeddedIndexWitness) Search(ctx context.Context, keyword string) ([]int64, error) {
	s.ctx, s.keyword = ctx, keyword
	return []int64{6, 3}, ctx.Err()
}
func (s *embeddedIndexWitness) Put(ctx context.Context, id int64, fields map[string]any) error {
	s.ctx, s.id, s.fields = ctx, id, fields
	return ctx.Err()
}
func (s *embeddedIndexWitness) Delete(ctx context.Context, id int64) error {
	s.ctx, s.id = ctx, id
	return ctx.Err()
}

func TestHistoricEmbeddedIndexPreservesTypedPayloadAndContext(t *testing.T) {
	if legacySearch(nil) != nil || legacyProjection(nil) != nil {
		t.Fatal("absent index became configured")
	}
	s := new(embeddedIndexWitness)
	ctx := t.Context()
	found, err := legacySearch(s).Candidates(ctx, read.KeywordQuery{Keyword: "legacy"})
	if err != nil || !slices.Equal(found.IDs, []int64{6, 3}) || s.ctx != ctx || s.keyword != "legacy" {
		t.Fatal(found, err)
	}
	writer := legacyProjection(s)
	p := publication.Projection{VideoID: 6, Title: json.RawMessage("null"), Category: json.RawMessage(`"demo"`), Tags: json.RawMessage("[]")}
	if err := writer.Publish(ctx, p); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"kvid": int64(6), "title": json.RawMessage("null"), "videoCategory": json.RawMessage(`"demo"`), "videoTagList": json.RawMessage("[]")}
	if s.id != 6 || s.ctx != ctx || !reflect.DeepEqual(s.fields, want) {
		t.Fatal(s.fields)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := writer.Delete(cancelled, 13); !errors.Is(err, context.Canceled) || s.id != 13 || s.ctx != cancelled {
		t.Fatal(s.id, err)
	}
}

package indexing_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/indexing"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/registry"
)

type memDocStore struct {
	api.Store
	docs map[string]api.SearchDocument
}

func (m *memDocStore) UpsertDocument(_ context.Context, doc api.SearchDocument) error {
	if m.docs == nil {
		m.docs = map[string]api.SearchDocument{}
	}
	m.docs[doc.DocKey] = doc
	return nil
}

func (m *memDocStore) DeleteDocument(_ context.Context, kind, id string) (bool, error) {
	k := api.MakeDocKey(kind, id)
	_, ok := m.docs[k]
	delete(m.docs, k)
	return ok, nil
}

func (m *memDocStore) GetDocument(_ context.Context, kind, id string) (api.SearchDocument, bool, error) {
	k := api.MakeDocKey(kind, id)
	doc, ok := m.docs[k]
	return doc, ok, nil
}

func (m *memDocStore) ScanDocuments(_ context.Context, _ []string, afterDocKey string, limit int) ([]api.SearchDocument, error) {
	var keys []string
	for k := range m.docs {
		if k > afterDocKey {
			keys = append(keys, k)
		}
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	out := make([]api.SearchDocument, 0, len(keys))
	for _, k := range keys {
		out = append(out, m.docs[k])
	}
	return out, nil
}

type stubEmbedder struct {
	vec []float32
}

func (s stubEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = s.vec
	}
	return out, nil
}
func (s stubEmbedder) Dimensions() int { return len(s.vec) }

type stubIndexClient struct {
	enabled  bool
	fail     bool
	upserted []search.Document
	deleted  []string
}

func (s *stubIndexClient) Enabled() bool                                         { return s.enabled }
func (s *stubIndexClient) EnsureSchema(context.Context, []string) error          { return nil }
func (s *stubIndexClient) Search(context.Context, search.Query) (search.SearchResult, error) {
	return search.SearchResult{}, nil
}
func (s *stubIndexClient) Suggest(context.Context, string, int) ([]string, error) { return nil, nil }
func (s *stubIndexClient) Upsert(_ context.Context, doc search.Document) error {
	if s.fail {
		return errors.New("upstream unavailable")
	}
	s.upserted = append(s.upserted, doc)
	return nil
}
func (s *stubIndexClient) Delete(_ context.Context, kind, id string) error {
	if s.fail {
		return errors.New("upstream unavailable")
	}
	s.deleted = append(s.deleted, kind+":"+id)
	return nil
}

type stubEnqueuer struct {
	reqs []jobs.Request
}

func (e *stubEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	e.reqs = append(e.reqs, req)
	return "job-1", nil
}
func (e *stubEnqueuer) CancelByDedupe(context.Context, string) error { return nil }
func (e *stubEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

func samplePNGBase64(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: 100, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestIndexerEnrichesPinyinEmbeddingImageHashAndRetriesOnFailure(t *testing.T) {
	st := &memDocStore{}
	idxClient := &stubIndexClient{enabled: true}
	enq := &stubEnqueuer{}
	svc := &indexing.Service{
		Store:       st,
		IndexClient: idxClient,
		Embedder:    stubEmbedder{vec: []float32{0.5, 0.5, 0.7}},
		Jobs:        enq,
	}

	b64 := samplePNGBase64(t)
	err := svc.UpsertDocument(context.Background(), search.Document{
		ID:    "v100",
		Kind:  api.KindVideo,
		Title: "音樂現場Live",
		Body:  "Full concert recording",
		Tags:  []string{"音樂"},
		Extra: map[string]any{
			"shortCode":   "DK1AbCdEf123",
			"imageBase64": b64,
		},
	})
	if err != nil {
		t.Fatalf("UpsertDocument: %v", err)
	}

	doc, ok := st.docs["video:v100"]
	if !ok {
		t.Fatalf("document not persisted locally")
	}
	if doc.NormalizedTitle != "音乐现场live" {
		t.Fatalf("NormalizedTitle = %q, want 音乐现场live", doc.NormalizedTitle)
	}
	if !strings.Contains(doc.Pinyin, "yinyue") {
		t.Fatalf("expected auto-computed pinyin, got %q", doc.Pinyin)
	}
	if len(doc.Embedding) != 3 {
		t.Fatalf("expected auto-computed embedding of len 3, got %v", doc.Embedding)
	}
	if !doc.HasPHash || !doc.HasDHash || !strings.HasPrefix(doc.ImageHash, "p:") {
		t.Fatalf("expected auto-computed pHash+dHash, got hash=%q hasP=%v hasD=%v", doc.ImageHash, doc.HasPHash, doc.HasDHash)
	}
	if _, leaked := doc.Extra["imageBase64"]; leaked {
		t.Fatalf("raw imageBase64 must be stripped from persisted Extra")
	}
	if len(idxClient.upserted) != 1 {
		t.Fatalf("expected external index upsert, got %d", len(idxClient.upserted))
	}

	// Simulate external failure -> degrades locally and queues retry job.
	idxClient.fail = true
	if err := svc.UpsertDocument(context.Background(), search.Document{ID: "v101", Kind: api.KindVideo, Title: "Retry Test"}); err != nil {
		t.Fatalf("expected degrade-to-local + retry queue on external failure, got %v", err)
	}
	if len(enq.reqs) != 1 || enq.reqs[0].Kind != api.JobKindIndexDocument {
		t.Fatalf("expected retry job enqueued, got %+v", enq.reqs)
	}

	// Process queued job through ProcessJob.
	idxClient.fail = false
	if err := svc.ProcessJob(context.Background(), enq.reqs[0].Payload); err != nil {
		t.Fatalf("ProcessJob: %v", err)
	}
	if len(idxClient.upserted) != 2 {
		t.Fatalf("expected retried upsert to reach external index, got %d", len(idxClient.upserted))
	}

	// Verify offline bulk ReindexExternal pulls missing items from search.sources@1 and pushes all local projections.
	sources := registry.NewSources()
	if err := sources.AddSearchSource(content.SearchSource{
		Kind: api.KindArticle,
		SearchLocal: func(context.Context, content.SearchFallbackQuery) ([]content.SearchItem, error) {
			return []content.SearchItem{{
				Kind:  api.KindArticle,
				ID:    "art-77",
				Title: "Backfilled Article",
			}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	idxClient.upserted = nil
	rep, err := svc.ReindexExternal(context.Background(), nil, sources.Seal())
	if err != nil {
		t.Fatalf("ReindexExternal: %v", err)
	}
	if rep.ReindexedDocuments != 3 || len(idxClient.upserted) != 3 {
		t.Fatalf("expected 3 documents reindexed (2 videos + 1 backfilled article), got report=%+v upserted=%d", rep, len(idxClient.upserted))
	}
}

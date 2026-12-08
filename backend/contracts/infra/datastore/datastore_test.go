package datastore_test

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type sampleNested struct {
	Views int64 `store:"views"`
	Likes int64 `store:"likes"`
}

type sampleRecord struct {
	ID        string            `store:"_id,omitempty"`
	Title     string            `store:"title"`
	Tags      []string          `store:"tags,omitempty"`
	Score     int64             `store:"score"`
	Budget    int64             `store:"budget"`
	Spent     int64             `store:"spent"`
	Stats     sampleNested      `store:"stats"`
	Labels    map[string]string `store:"labels,omitempty"`
	CreatedAt time.Time         `store:"createdAt"`
	RawBlob   []byte            `store:"rawBlob,omitempty"`
	Secret    string            `store:"-"`
}

func TestEncodeDecodeRoundTripAndCanonicalJSON(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 123456000, time.UTC)
	in := sampleRecord{
		ID:        datastore.NewID(),
		Title:     "Stalwart Multi-Store",
		Tags:      []string{"go", "sqlite"},
		Score:     9007199254740993, // > 2^53 to verify exact int64 preservation!
		Budget:    1000,
		Spent:     250,
		Stats:     sampleNested{Views: 42, Likes: 7},
		Labels:    map[string]string{"env": "prod"},
		CreatedAt: now,
		RawBlob:   []byte{0xde, 0xad, 0xbe, 0xef},
		Secret:    "must-not-persist",
	}

	doc, err := datastore.EncodeDoc(in)
	if err != nil {
		t.Fatalf("EncodeDoc: %v", err)
	}
	if _, leaked := doc["Secret"]; leaked {
		t.Fatal("store:\"-\" field leaked into encoded document")
	}

	raw, err := datastore.MarshalCanonicalJSON(doc)
	if err != nil {
		t.Fatalf("MarshalCanonicalJSON: %v", err)
	}
	reloaded, err := datastore.UnmarshalCanonicalJSON(raw)
	if err != nil {
		t.Fatalf("UnmarshalCanonicalJSON: %v", err)
	}
	var out sampleRecord
	if err := datastore.DecodeDoc(reloaded, &out); err != nil {
		t.Fatalf("DecodeDoc: %v", err)
	}
	if out.Score != in.Score {
		t.Fatalf("int64 precision lost: got %d want %d", out.Score, in.Score)
	}
	if !out.CreatedAt.Equal(now) {
		t.Fatalf("timestamp mismatch: got %v want %v", out.CreatedAt, now)
	}
	if string(out.RawBlob) != string(in.RawBlob) || out.Stats.Views != 42 || out.Labels["env"] != "prod" {
		t.Fatalf("decoded mismatch: %+v", out)
	}
}

func TestFilterMutationAndGroupEvaluation(t *testing.T) {
	doc := datastore.Document{
		"_id":    "w1",
		"title":  "Hello DokiDoki",
		"tags":   []any{"anime", "manga"},
		"budget": int64(500),
		"spent":  int64(200),
		"stats":  map[string]any{"views": int64(10)},
	}

	f := datastore.And(
		datastore.In("tags", []string{"manga", "photo"}),
		datastore.FieldCmp("spent", datastore.OpLt, "budget"),
		datastore.Contains("title", "dokidoki", true),
		datastore.Gte("stats.views", 10),
	)
	ok, err := datastore.MatchFilter(doc, f)
	if err != nil || !ok {
		t.Fatalf("expected filter match, ok=%v err=%v", ok, err)
	}

	mut := datastore.NewMutation().
		Inc("spent", 50).
		Inc("stats.views", 5).
		Max("budget", 600).
		AddToSet("tags", "anime", "art").
		SetOnInsert("createdAt", int64(999))
	changed, err := datastore.ApplyMutation(doc, mut, false)
	if err != nil || !changed {
		t.Fatalf("ApplyMutation: changed=%v err=%v", changed, err)
	}
	if v, _ := datastore.ExtractPath(doc, "spent"); v != int64(250) {
		t.Fatalf("spent = %v, want 250", v)
	}
	if v, _ := datastore.ExtractPath(doc, "stats.views"); v != int64(15) {
		t.Fatalf("stats.views = %v, want 15", v)
	}
	if _, exists := datastore.ExtractPath(doc, "createdAt"); exists {
		t.Fatal("SetOnInsert should not run on update")
	}

	// GroupQuery with UnwindPath
	docs := []datastore.Document{
		doc,
		{"_id": "w2", "tags": []any{"anime"}, "spent": int64(100)},
	}
	rows, err := datastore.EvaluateGroupQuery(docs, datastore.GroupQuery{
		UnwindPath: "tags",
		GroupBy:    []string{"tags"},
		Metrics: []datastore.GroupMetric{
			{As: "count", Func: datastore.AggCount},
			{As: "totalSpent", Func: datastore.AggSum, Field: "spent"},
		},
		Sort: []datastore.SortField{datastore.Desc("count"), datastore.Asc("tags")},
	})
	if err != nil {
		t.Fatalf("EvaluateGroupQuery: %v", err)
	}
	if len(rows) != 3 || rows[0]["tags"] != "anime" || rows[0]["count"] != int64(2) || rows[0]["totalSpent"] != int64(350) {
		t.Fatalf("unexpected group rows: %+v", rows)
	}
}

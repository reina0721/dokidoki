package engine

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
)

func TestDisabledWhenEndpointsEmpty(t *testing.T) {
	cfg, err := Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	c := New(cfg, &http.Client{}, nil)
	if c.Enabled() {
		t.Fatal("expected Enabled() == false when endpoints empty")
	}
	if err := c.EnsureSchema(t.Context(), nil); !errors.Is(err, ErrDisabled) {
		t.Fatalf("EnsureSchema disabled = %v, want ErrDisabled", err)
	}
	if _, err := c.Search(t.Context(), search.Query{Keyword: "test"}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Search disabled = %v, want ErrDisabled", err)
	}
}

func TestBuildPinyinGeneration(t *testing.T) {
	got := BuildPinyin("初音未来 Vocaloid 演唱会", []string{"音乐"})
	for _, want := range []string{"chu", "yin", "wei", "lai", "chuyinweilai", "cywl", "yanchanghui", "ych", "yinyue"} {
		if !strings.Contains(got, want) {
			t.Fatalf("BuildPinyin(%q) missing %q", got, want)
		}
	}
}

func TestSearchIndexFullLifecycleMockHTTP(t *testing.T) {
	var mu sync.Mutex
	indexExists := false
	var createPayload map[string]any
	var upsertedDoc search.Document
	var deletedPath string
	var searchCalls []map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "indexer" || pass != "secret-pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodHead && r.URL.Path == "/dokidoki_unified_v1":
			if !indexExists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodPut && r.URL.Path == "/dokidoki_unified_v1":
			_ = json.NewDecoder(r.Body).Decode(&createPayload)
			indexExists = true
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"acknowledged":true}`))

		case r.Method == http.MethodPut && r.URL.Path == "/dokidoki_unified_v1/_mapping":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"acknowledged":true}`))

		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/dokidoki_unified_v1/_doc/"):
			_ = json.NewDecoder(r.Body).Decode(&upsertedDoc)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"result":"created"}`))

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/dokidoki_unified_v1/_doc/"):
			deletedPath = r.URL.Path
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"result":"deleted"}`))

		case r.Method == http.MethodPost && r.URL.Path == "/dokidoki_unified_v1/_search":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			searchCalls = append(searchCalls, body)
			w.Header().Set("Content-Type", "application/json")

			// Distinguish kNN vector search, suggest query, and lexical search.
			if _, isKNN := body["knn"]; isKNN {
				_, _ = w.Write([]byte(`{
					"took": 4,
					"hits": {
						"total": {"value": 2},
						"hits": [
							{"_id": "video:v2", "_score": 0.98, "_source": {"id": "v2", "kind": "video", "title": "语义最相近视频", "authorUid": 100, "publishedAt": 2000}},
							{"_id": "video:v1", "_score": 0.85, "_source": {"id": "v1", "kind": "video", "title": "初音未来演唱会", "authorUid": 100, "publishedAt": 1500}}
						]
					}
				}`))
				return
			}
			if _, isSuggest := body["_source"]; isSuggest {
				_, _ = w.Write([]byte(`{
					"took": 2,
					"hits": {
						"total": {"value": 3},
						"hits": [
							{"_id": "video:v1", "_score": 5.0, "_source": {"title": "初音未来演唱会"}},
							{"_id": "video:v1b", "_score": 4.0, "_source": {"title": "初音未来演唱会"}},
							{"_id": "video:v3", "_score": 3.0, "_source": {"title": "初音未来翻唱"}}
						]
					}
				}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"took": 6,
				"hits": {
					"total": {"value": 2},
					"hits": [
						{"_id": "video:v1", "_score": 9.5, "_source": {"id": "v1", "kind": "video", "title": "初音未来演唱会", "authorUid": 100, "publishedAt": 1500}, "highlight": {"body": ["<em>初音未来</em>全场实录"]}},
						{"_id": "video:v3", "_score": 6.0, "_source": {"id": "v3", "kind": "video", "title": "初音未来翻唱", "authorUid": 100, "publishedAt": 1200}}
					]
				}
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg, err := Load(t.Context(), configport.Values{
		"SEARCH_INDEX_ENDPOINTS": srv.URL,
		"SEARCH_INDEX_NAME":      "dokidoki_unified_v1",
		"SEARCH_INDEX_USERNAME":  "indexer",
		"SEARCH_INDEX_PASSWORD":  "secret-pw",
		"SEARCH_INDEX_ANALYZER":  "ik_max_word",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	client := New(cfg, srv.Client(), nil)
	if !client.Enabled() {
		t.Fatal("expected Enabled() == true")
	}

	// 1. EnsureSchema creates index with analyzer, synonym filter, autocomplete, dense_vector, imageHash.
	if err := client.EnsureSchema(t.Context(), []string{"miku, 初音未来"}); err != nil {
		t.Fatalf("EnsureSchema create: %v", err)
	}
	rawSchema, _ := json.Marshal(createPayload)
	schemaText := string(rawSchema)
	for _, needle := range []string{"ik_max_word", "synonym_filter", "edge_ngram_tokenizer", "dense_vector", "imageHash", "autocomplete"} {
		if !strings.Contains(schemaText, needle) {
			t.Fatalf("EnsureSchema payload missing %q: %s", needle, schemaText)
		}
	}
	// Idempotent second EnsureSchema updates mapping cleanly.
	if err := client.EnsureSchema(t.Context(), []string{"miku, 初音未来"}); err != nil {
		t.Fatalf("EnsureSchema update: %v", err)
	}

	// 2. Upsert auto-populates Pinyin tokens.
	if err := client.Upsert(t.Context(), search.Document{
		ID:          "v1",
		Kind:        "video",
		Title:       "初音未来演唱会",
		Tags:        []string{"音乐"},
		AuthorUID:   100,
		Partition:   "music",
		PublishedAt: 1500,
		ImageHash:   "phash-abc",
		Embedding:   []float32{0.6, 0.8},
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if !strings.Contains(upsertedDoc.Pinyin, "chuyinweilai") || !strings.Contains(upsertedDoc.Pinyin, "cywl") {
		t.Fatalf("Upsert did not populate pinyin: %q", upsertedDoc.Pinyin)
	}

	// 3. Multi-filter Search with exact phrases, exclude terms, and sort.
	author := int64(100)
	hasSubs := true
	minDur := 60.0
	maxDur := 3600.0
	pubFrom := int64(1000)
	pubTo := int64(3000)
	lexRes, err := client.Search(t.Context(), search.Query{
		Keyword:       "初音未来",
		Kinds:         []string{"video", "article"},
		AuthorUID:     &author,
		Partition:     "music",
		SubPartition:  "live",
		HasSubtitles:  &hasSubs,
		MinDuration:   &minDur,
		MaxDuration:   &maxDur,
		PublishedFrom: &pubFrom,
		PublishedTo:   &pubTo,
		ExactPhrases:  []string{"演唱会"},
		ExcludeTerms:  []string{"广告"},
		SortBy:        "views",
		Page:          1,
		PageSize:      10,
	})
	if err != nil {
		t.Fatalf("Search multi-filter: %v", err)
	}
	if len(lexRes.Hits) != 2 || lexRes.Total != 2 || lexRes.Hits[0].Snippet != "<em>初音未来</em>全场实录" {
		t.Fatalf("unexpected lexical search result: %+v", lexRes)
	}
	lexBodyJSON, _ := json.Marshal(searchCalls[len(searchCalls)-1])
	lexBodyStr := string(lexBodyJSON)
	for _, needle := range []string{`"authorUid":100`, `"partition":"music"`, `"subPartition":"live"`, `"hasSubtitles":true`, `"durationSeconds"`, `"publishedAt"`, `"phrase"`, `"must_not"`, `"views"`} {
		if !strings.Contains(lexBodyStr, needle) {
			t.Fatalf("multi-filter query missing %s: %s", needle, lexBodyStr)
		}
	}

	// 4. Hybrid vector Search (RRF fusion ranks v1 first because it appears in both lexical and vector legs).
	hybRes, err := client.Search(t.Context(), search.Query{
		Keyword:     "初音未来",
		Kinds:       []string{"video"},
		Vector:      []float32{0.6, 0.8},
		VectorAlpha: 0.5,
		Page:        1,
		PageSize:    5,
	})
	if err != nil {
		t.Fatalf("Search hybrid: %v", err)
	}
	if hybRes.Degraded || len(hybRes.Hits) != 3 || hybRes.Hits[0].ID != "v1" {
		t.Fatalf("unexpected hybrid RRF result (v1 should rank first across both legs): %+v", hybRes)
	}

	// 5. Suggest deduplicates pinyin + title prefix suggestions.
	sugs, err := client.Suggest(t.Context(), "cywl", 5)
	if err != nil {
		t.Fatalf("Suggest: %v", err)
	}
	if len(sugs) != 2 || sugs[0] != "初音未来演唱会" || sugs[1] != "初音未来翻唱" {
		t.Fatalf("unexpected suggestions: %v", sugs)
	}

	// 6. Delete targets composite document ID.
	if err := client.Delete(t.Context(), "video", "v1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if deletedPath != "/dokidoki_unified_v1/_doc/video:v1" {
		t.Fatalf("unexpected delete path: %q", deletedPath)
	}
}

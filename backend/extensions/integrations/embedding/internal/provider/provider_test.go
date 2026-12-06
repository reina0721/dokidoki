package provider

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func l2Norm(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func TestLocalEmbedderDeterminismNormalizationAndSimilarity(t *testing.T) {
	cfg, err := Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if cfg.Dimensions != 64 {
		t.Fatalf("default local dimensions = %d, want 64", cfg.Dimensions)
	}
	adapter := New(cfg, nil)
	if adapter.Dimensions() != 64 {
		t.Fatalf("Dimensions() = %d, want 64", adapter.Dimensions())
	}

	vecs, err := adapter.Embed(t.Context(), []string{
		"初音未来 演唱会 完整版 直播",
		"初音未来 演唱会 直播 视频",
		"golang distributed search engine architecture",
		"golang search engine architecture tutorial",
	})
	if err != nil {
		t.Fatalf("Embed local: %v", err)
	}
	if len(vecs) != 4 {
		t.Fatalf("got %d vectors, want 4", len(vecs))
	}
	for i, v := range vecs {
		if len(v) != 64 {
			t.Fatalf("vec[%d] len = %d, want 64", i, len(v))
		}
		if norm := l2Norm(v); math.Abs(norm-1.0) > 1e-4 {
			t.Fatalf("vec[%d] norm = %f, want ~1.0", i, norm)
		}
	}

	// Deterministic across repeated invocations.
	again, err := adapter.Embed(t.Context(), []string{"初音未来 演唱会 完整版 直播"})
	if err != nil {
		t.Fatal(err)
	}
	if sim := cosine(vecs[0], again[0]); math.Abs(sim-1.0) > 1e-5 {
		t.Fatalf("identical text cosine = %f, want 1.0", sim)
	}

	// Similar CJK pair must score significantly higher than unrelated cross-topic pair.
	simCJK := cosine(vecs[0], vecs[1])
	simLatin := cosine(vecs[2], vecs[3])
	simUnrelated := cosine(vecs[0], vecs[2])
	if simCJK <= 0.4 || simCJK <= simUnrelated+0.3 {
		t.Fatalf("expected high CJK semantic similarity: simCJK=%f simUnrelated=%f", simCJK, simUnrelated)
	}
	if simLatin <= 0.4 || simLatin <= simUnrelated+0.3 {
		t.Fatalf("expected high Latin semantic similarity: simLatin=%f simUnrelated=%f", simLatin, simUnrelated)
	}
}

func TestRemoteOpenAICompatEmbedderMockHTTP(t *testing.T) {
	var gotPath, gotAuth string
	var gotReq struct {
		Model      string   `json:"model"`
		Input      []string `json:"input"`
		Dimensions int      `json:"dimensions"`
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		// Return out-of-order indices to confirm index-based reordering + L2 normalization.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 1, "embedding": []float32{0, 3, 4}},
				{"index": 0, "embedding": []float32{3, 4, 0}},
			},
		})
	}))
	defer srv.Close()

	// Default remote dimensions is 1536 when EMBEDDING_DIMENSIONS is omitted.
	defaultRemote, err := Load(t.Context(), configport.Values{
		"EMBEDDING_ENDPOINT": srv.URL,
	})
	if err != nil {
		t.Fatalf("Load remote default: %v", err)
	}
	if defaultRemote.Dimensions != 1536 {
		t.Fatalf("default remote dimensions = %d, want 1536", defaultRemote.Dimensions)
	}

	cfg, err := Load(t.Context(), configport.Values{
		"EMBEDDING_ENDPOINT":   srv.URL,
		"EMBEDDING_API_KEY":    "emb-secret",
		"EMBEDDING_MODEL":      "bge-m3",
		"EMBEDDING_DIMENSIONS": "3",
	})
	if err != nil {
		t.Fatalf("Load remote: %v", err)
	}
	adapter := New(cfg, srv.Client())
	vecs, err := adapter.Embed(t.Context(), []string{"first", "second"})
	if err != nil {
		t.Fatalf("Embed remote: %v", err)
	}
	if gotPath != "/v1/embeddings" || gotAuth != "Bearer emb-secret" || gotReq.Model != "bge-m3" || gotReq.Dimensions != 3 {
		t.Fatalf("unexpected remote request: path=%q auth=%q req=%+v", gotPath, gotAuth, gotReq)
	}
	if len(vecs) != 2 || math.Abs(float64(vecs[0][0])-0.6) > 1e-5 || math.Abs(float64(vecs[1][2])-0.8) > 1e-5 {
		t.Fatalf("unexpected reordered/normalized vectors: %+v", vecs)
	}

	if _, err := New(cfg, nil).Embed(t.Context(), []string{"first"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable without http client, got %v", err)
	}
}

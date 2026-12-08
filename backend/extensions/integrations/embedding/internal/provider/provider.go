package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const maxResponseBytes = 16 << 20

var ErrUnavailable = errors.New("embedding provider is unavailable")

type Adapter struct {
	settings Settings
	http     *http.Client
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[DynamicSettings]
	liveSnap bool
}

func New(s Settings, client *http.Client) *Adapter {
	if s.Dimensions <= 0 {
		if s.Endpoint != "" {
			s.Dimensions = defaultRemoteDimensions
		} else {
			s.Dimensions = defaultLocalDimensions
		}
	}
	return &Adapter{
		settings: s,
		http:     client,
	}
}

func (a *Adapter) WithGate(gate dependency.Gate) *Adapter {
	a.gate = gate
	return a
}

func (a *Adapter) WithRuntimeCfg(reader runtimecfg.Reader) *Adapter {
	a.reader = reader
	if reader == nil {
		return a
	}
	_, a.liveSnap = reader.(runtimecfg.SnapshotProvider)
	a.snap = runtimecfg.NewSnapshot(reader, Namespace, a.settings.Dynamic())
	return a
}

func (a *Adapter) currentSettings(ctx context.Context) Settings {
	if a.snap != nil && a.liveSnap {
		return applyDynamic(a.settings, a.snap.Get())
	}
	if a.reader != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		if loaded, _, err := runtimecfg.Load(ctx, a.reader, Namespace, a.settings.Dynamic()); err == nil {
			return applyDynamic(a.settings, loaded)
		}
	}
	return a.settings
}

func (a *Adapter) Dimensions() int {
	return a.currentSettings(context.Background()).Dimensions
}

func (a *Adapter) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	cfg := a.currentSettings(ctx)
	if cfg.Endpoint == "" {
		out := make([][]float32, len(texts))
		for i, text := range texts {
			out[i] = localEmbed(text, cfg.Dimensions)
		}
		return out, nil
	}
	return a.embedRemote(ctx, cfg, texts)
}

func (a *Adapter) embedRemote(ctx context.Context, cfg Settings, texts []string) (vecs [][]float32, opErr error) {
	if a.http == nil {
		return nil, ErrUnavailable
	}
	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, a.gate)
	if err != nil {
		return nil, err
	}
	defer func() {
		finish(opErr != nil && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	model := cfg.Model
	if model == "" {
		model = defaultRemoteModel
	}
	payload, err := json.Marshal(struct {
		Model      string   `json:"model"`
		Input      []string `json:"input"`
		Dimensions int      `json:"dimensions,omitempty"`
	}{
		Model:      model,
		Input:      texts,
		Dimensions: cfg.Dimensions,
	})
	if err != nil {
		return nil, ErrUnavailable
	}

	endpoint := resolveEmbeddingsEndpoint(cfg.Endpoint)
	req, err := http.NewRequestWithContext(gatedCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	resp, err := a.http.Do(req)
	if err != nil {
		return nil, transport.HTTPFailure(err, ErrUnavailable)
	}
	defer func() {
		_ = resp.Body.Close() // Embedding response body is bounded-decoded before closing connection.
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}

	var decoded struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}
	if len(decoded.Data) != len(texts) {
		return nil, fmt.Errorf("%w: expected %d embeddings, got %d", ErrUnavailable, len(texts), len(decoded.Data))
	}

	result := make([][]float32, len(texts))
	seen := make([]bool, len(texts))
	for _, item := range decoded.Data {
		if item.Index < 0 || item.Index >= len(texts) || seen[item.Index] {
			return nil, fmt.Errorf("%w: invalid embedding index %d", ErrUnavailable, item.Index)
		}
		seen[item.Index] = true
		result[item.Index] = normalizeFloat32(item.Embedding)
	}
	return result, nil
}

func resolveEmbeddingsEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	trimmed := strings.TrimRight(u.Path, "/")
	switch trimmed {
	case "", "/v1":
		u.Path = "/v1/embeddings"
		return u.String()
	default:
		return raw
	}
}

// localEmbed produces a deterministic L2-normalized feature-hashing vector over
// CJK character n-grams (1/2/3-grams) and Latin word/trigram tokens.
func localEmbed(text string, dims int) []float32 {
	if dims <= 0 {
		dims = defaultLocalDimensions
	}
	acc := make([]float64, dims)
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return make([]float32, dims)
	}

	addFeature := func(prefix, feat string, weight float64) {
		h := hashFeature(prefix + ":" + feat)
		idx := int(h % uint64(dims))
		sign := 1.0
		if ((h >> 32) & 1) == 1 {
			sign = -1.0
		}
		acc[idx] += sign * weight
	}

	var cjkRun []rune
	var wordRun []rune

	flushCJK := func() {
		n := len(cjkRun)
		for i := 0; i < n; i++ {
			addFeature("c1", string(cjkRun[i]), 1.0)
			if i+1 < n {
				addFeature("c2", string(cjkRun[i:i+2]), 2.0)
			}
			if i+2 < n {
				addFeature("c3", string(cjkRun[i:i+3]), 1.5)
			}
		}
		cjkRun = cjkRun[:0]
	}

	flushWord := func() {
		n := len(wordRun)
		if n == 0 {
			return
		}
		w := string(wordRun)
		addFeature("w", w, 2.2)
		if n >= 3 {
			padded := "^" + w + "$"
			pr := []rune(padded)
			for i := 0; i+3 <= len(pr); i++ {
				addFeature("g3", string(pr[i:i+3]), 0.8)
			}
		}
		wordRun = wordRun[:0]
	}

	for _, r := range lower {
		switch {
		case isCJK(r):
			flushWord()
			cjkRun = append(cjkRun, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			wordRun = append(wordRun, r)
		default:
			flushCJK()
			flushWord()
		}
	}
	flushCJK()
	flushWord()

	return normalizeFloat64(acc)
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func hashFeature(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func normalizeFloat64(vec []float64) []float32 {
	var normSq float64
	for _, v := range vec {
		normSq += v * v
	}
	out := make([]float32, len(vec))
	if normSq == 0 {
		return out
	}
	inv := 1.0 / math.Sqrt(normSq)
	for i, v := range vec {
		out[i] = float32(v * inv)
	}
	return out
}

func normalizeFloat32(vec []float32) []float32 {
	var normSq float64
	for _, v := range vec {
		f := float64(v)
		normSq += f * f
	}
	out := make([]float32, len(vec))
	if normSq == 0 {
		return out
	}
	inv := 1.0 / math.Sqrt(normSq)
	for i, v := range vec {
		out[i] = float32(float64(v) * inv)
	}
	return out
}

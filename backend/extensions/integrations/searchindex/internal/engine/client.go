package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const (
	maxResponseBytes = 8 << 20
	defaultPageSize  = 20
	maxPageSize      = 100
	defaultSuggestN  = 10
	maxSuggestN      = 50
	rrfConstantK     = 60.0
	defaultAlpha     = 0.5
)

var (
	ErrDisabled        = errors.New("search index is disabled")
	ErrInvalidDocument = errors.New("search document requires non-empty kind and id")
	ErrUpstream        = errors.New("search index upstream operation failed")
)

type Client struct {
	settings Settings
	http     *http.Client
	gate     dependency.Gate
	rr       atomic.Uint64
}

func New(s Settings, httpClient *http.Client, gate dependency.Gate) *Client {
	if s.IndexName == "" {
		s.IndexName = DefaultIndexName
	}
	if s.Analyzer == "" {
		s.Analyzer = AnalyzerStandard
	}
	return &Client{
		settings: s,
		http:     httpClient,
		gate:     gate,
	}
}

func (c *Client) Enabled() bool {
	return len(c.settings.Endpoints) > 0 && c.http != nil
}

func compositeDocID(kind, id string) string {
	return strings.TrimSpace(kind) + ":" + strings.TrimSpace(id)
}

func (c *Client) EnsureSchema(ctx context.Context, synonyms []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.Enabled() {
		return ErrDisabled
	}

	indexPath := "/" + url.PathEscape(c.settings.IndexName)
	status, err := c.doJSON(ctx, http.MethodHead, indexPath, nil, nil)
	if err != nil && status != http.StatusNotFound {
		return err
	}

	mappings := buildMappings()
	if status == http.StatusNotFound {
		createBody := map[string]any{
			"settings": buildIndexSettings(c.settings.Analyzer, synonyms),
			"mappings": mappings,
		}
		_, err = c.doJSON(ctx, http.MethodPut, indexPath, createBody, nil)
		return err
	}

	_, err = c.doJSON(ctx, http.MethodPut, indexPath+"/_mapping", mappings, nil)
	return err
}

func (c *Client) Upsert(ctx context.Context, doc search.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(doc.Kind) == "" || strings.TrimSpace(doc.ID) == "" {
		return ErrInvalidDocument
	}

	if strings.TrimSpace(doc.Pinyin) == "" {
		doc.Pinyin = BuildPinyin(doc.Title, doc.Tags)
	}

	docPath := fmt.Sprintf("/%s/_doc/%s", url.PathEscape(c.settings.IndexName), url.PathEscape(compositeDocID(doc.Kind, doc.ID)))
	_, err := c.doJSON(ctx, http.MethodPut, docPath, doc, nil)
	return err
}

func (c *Client) Delete(ctx context.Context, kind, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(kind) == "" || strings.TrimSpace(id) == "" {
		return ErrInvalidDocument
	}

	docPath := fmt.Sprintf("/%s/_doc/%s", url.PathEscape(c.settings.IndexName), url.PathEscape(compositeDocID(kind, id)))
	status, err := c.doJSON(ctx, http.MethodDelete, docPath, nil, nil)
	if status == http.StatusNotFound {
		return nil
	}
	return err
}

type searchPayload struct {
	From           int            `json:"from,omitempty"`
	Size           int            `json:"size"`
	TrackTotalHits bool           `json:"track_total_hits,omitempty"`
	Query          map[string]any `json:"query,omitempty"`
	KNN            map[string]any `json:"knn,omitempty"`
	Sort           []any          `json:"sort,omitempty"`
	Highlight      map[string]any `json:"highlight,omitempty"`
	Source         any            `json:"_source,omitempty"`
}

type searchResponse struct {
	Took     int64 `json:"took"`
	TimedOut bool  `json:"timed_out"`
	Hits     struct {
		Total struct {
			Value int64 `json:"value"`
		} `json:"total"`
		Hits []searchResponseHit `json:"hits"`
	} `json:"hits"`
}

type searchResponseHit struct {
	ID        string              `json:"_id"`
	Score     float64             `json:"_score"`
	Source    search.Document     `json:"_source"`
	Highlight map[string][]string `json:"highlight"`
}

func (c *Client) Search(ctx context.Context, q search.Query) (search.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return search.SearchResult{}, err
	}
	if !c.Enabled() {
		return search.SearchResult{}, ErrDisabled
	}

	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	from := (page - 1) * pageSize

	filters := buildFilters(q)
	lexicalQuery := buildLexicalQuery(q, filters)
	sorts := buildSort(q.SortBy)
	highlight := map[string]any{
		"fields": map[string]any{
			"title": map[string]any{"number_of_fragments": 1},
			"body":  map[string]any{"fragment_size": 160, "number_of_fragments": 1},
		},
	}

	searchPath := "/" + url.PathEscape(c.settings.IndexName) + "/_search"

	if len(q.Vector) == 0 {
		req := searchPayload{
			From:           from,
			Size:           pageSize,
			TrackTotalHits: true,
			Query:          lexicalQuery,
			Sort:           sorts,
			Highlight:      highlight,
		}
		var resp searchResponse
		if _, err := c.doJSON(ctx, http.MethodPost, searchPath, req, &resp); err != nil {
			return search.SearchResult{}, err
		}
		return toSearchResult(resp), nil
	}

	// Hybrid RRF fusion: fetch lexical + kNN candidates under identical structured filters.
	window := max(from+pageSize, 50)
	lexReq := searchPayload{
		From:           0,
		Size:           window,
		TrackTotalHits: true,
		Query:          lexicalQuery,
		Sort:           sorts,
		Highlight:      highlight,
	}
	var lexResp searchResponse
	if _, err := c.doJSON(ctx, http.MethodPost, searchPath, lexReq, &lexResp); err != nil {
		return search.SearchResult{}, err
	}

	knnClause := map[string]any{
		"field":          "embedding",
		"query_vector":   q.Vector,
		"k":              window,
		"num_candidates": max(window*2, 100),
	}
	if len(filters) > 0 {
		knnClause["filter"] = map[string]any{"bool": map[string]any{"filter": filters}}
	}
	vecReq := searchPayload{
		Size: window,
		KNN:  knnClause,
	}

	var vecResp searchResponse
	_, vecErr := c.doJSON(ctx, http.MethodPost, searchPath, vecReq, &vecResp)
	if vecErr != nil {
		// Graceful degradation to lexical hits when vector leg is unavailable.
		degraded := sliceSearchResult(toSearchResult(lexResp), from, pageSize)
		degraded.Degraded = true
		return degraded, nil
	}

	alpha := q.VectorAlpha
	if alpha <= 0 || alpha > 1 {
		alpha = defaultAlpha
	}
	return fuseRRF(lexResp, vecResp, alpha, from, pageSize), nil
}

func (c *Client) Suggest(ctx context.Context, prefix string, limit int) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !c.Enabled() {
		return nil, ErrDisabled
	}

	trimmed := strings.TrimSpace(prefix)
	if trimmed == "" {
		return []string{}, nil
	}
	if limit <= 0 {
		limit = defaultSuggestN
	}
	if limit > maxSuggestN {
		limit = maxSuggestN
	}

	req := searchPayload{
		Size:   limit * 2,
		Source: []string{"title"},
		Query: map[string]any{
			"bool": map[string]any{
				"should": []any{
					map[string]any{"match": map[string]any{"title.autocomplete": map[string]any{"query": trimmed, "boost": 3.0}}},
					map[string]any{"match": map[string]any{"pinyin": map[string]any{"query": strings.ToLower(trimmed), "boost": 2.5}}},
					map[string]any{"match_bool_prefix": map[string]any{"title": map[string]any{"query": trimmed, "boost": 2.0}}},
				},
				"minimum_should_match": 1,
			},
		},
	}

	searchPath := "/" + url.PathEscape(c.settings.IndexName) + "/_search"
	var resp searchResponse
	if _, err := c.doJSON(ctx, http.MethodPost, searchPath, req, &resp); err != nil {
		return nil, err
	}

	seen := make(map[string]bool, limit)
	out := make([]string, 0, limit)
	for _, hit := range resp.Hits.Hits {
		title := strings.TrimSpace(hit.Source.Title)
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true
		out = append(out, title)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) (statusCode int, operationErr error) {
	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		return 0, err
	}
	upstreamFailure := false
	defer func() {
		finish(upstreamFailure && parent.Err() == nil && !errors.Is(operationErr, context.Canceled))
	}()

	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return 0, fmt.Errorf("%w: marshal request: %v", ErrUpstream, err)
		}
	}

	n := len(c.settings.Endpoints)
	start := int(c.rr.Add(1)-1) % n
	var lastErr error
	var lastStatus int

	for attempt := 0; attempt < n; attempt++ {
		if err := gatedCtx.Err(); err != nil {
			return 0, err
		}
		base := c.settings.Endpoints[(start+attempt)%n]
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(gatedCtx, method, base+path, reader)
		if err != nil {
			return 0, fmt.Errorf("%w: build request: %v", ErrUpstream, err)
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Accept", "application/json")
		if c.settings.Username != "" {
			req.SetBasicAuth(c.settings.Username, c.settings.Password)
		}

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = transport.HTTPFailure(err, fmt.Errorf("%w: %v", ErrUpstream, err))
			if errors.Is(lastErr, context.Canceled) {
				return 0, lastErr
			}
			upstreamFailure = true
			continue
		}

		lastStatus = resp.StatusCode
		retryable := resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout
		if retryable && attempt+1 < n {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
			_ = resp.Body.Close() // Retryable node response discarded before failing over to next endpoint.
			upstreamFailure = true
			lastErr = fmt.Errorf("%w: status %d", ErrUpstream, resp.StatusCode)
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
			_ = resp.Body.Close() // Error response body drained and closed before returning status failure.
			if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
				upstreamFailure = true
			}
			return resp.StatusCode, fmt.Errorf("%w: status %d", ErrUpstream, resp.StatusCode)
		}

		if out != nil && method != http.MethodHead {
			decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out)
			_ = resp.Body.Close() // Response body is closed immediately after bounded JSON decoding.
			if decodeErr != nil {
				upstreamFailure = true
				return resp.StatusCode, fmt.Errorf("%w: decode response: %v", ErrUpstream, decodeErr)
			}
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
			_ = resp.Body.Close() // Response body drained and closed for status-only or write acknowledgments.
		}

		upstreamFailure = false
		return resp.StatusCode, nil
	}

	if lastErr == nil {
		lastErr = ErrUpstream
	}
	return lastStatus, lastErr
}

func buildIndexSettings(analyzer string, synonyms []string) map[string]any {
	var cleanSynonyms []string
	for _, s := range synonyms {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			cleanSynonyms = append(cleanSynonyms, trimmed)
		}
	}

	tokenizerName := "standard"
	filters := []string{"lowercase"}
	switch analyzer {
	case AnalyzerICU:
		tokenizerName = "icu_tokenizer"
		filters = []string{"icu_folding", "lowercase"}
	case AnalyzerIK:
		tokenizerName = "ik_max_word"
		filters = []string{"lowercase"}
	}

	filterDefs := map[string]any{}
	if len(cleanSynonyms) > 0 {
		filterDefs["synonym_filter"] = map[string]any{
			"type":     "synonym",
			"synonyms": cleanSynonyms,
		}
		filters = append(filters, "synonym_filter")
	}

	analysis := map[string]any{
		"tokenizer": map[string]any{
			"edge_ngram_tokenizer": map[string]any{
				"type":        "edge_ngram",
				"min_gram":    1,
				"max_gram":    20,
				"token_chars": []string{"letter", "digit"},
			},
		},
		"analyzer": map[string]any{
			"dokidoki_text": map[string]any{
				"type":      "custom",
				"tokenizer": tokenizerName,
				"filter":    filters,
			},
			"dokidoki_autocomplete": map[string]any{
				"type":      "custom",
				"tokenizer": "edge_ngram_tokenizer",
				"filter":    []string{"lowercase"},
			},
			"dokidoki_pinyin": map[string]any{
				"type":      "custom",
				"tokenizer": "edge_ngram_tokenizer",
				"filter":    []string{"lowercase"},
			},
		},
	}
	if len(filterDefs) > 0 {
		analysis["filter"] = filterDefs
	}
	return map[string]any{"analysis": analysis}
}

func buildMappings() map[string]any {
	return map[string]any{
		"properties": map[string]any{
			"id":   map[string]any{"type": "keyword"},
			"kind": map[string]any{"type": "keyword"},
			"title": map[string]any{
				"type":     "text",
				"analyzer": "dokidoki_text",
				"fields": map[string]any{
					"autocomplete": map[string]any{
						"type":            "text",
						"analyzer":        "dokidoki_autocomplete",
						"search_analyzer": "standard",
					},
					"keyword": map[string]any{"type": "keyword"},
				},
			},
			"body": map[string]any{
				"type":     "text",
				"analyzer": "dokidoki_text",
			},
			"tags": map[string]any{
				"type":     "text",
				"analyzer": "dokidoki_text",
				"fields": map[string]any{
					"keyword": map[string]any{"type": "keyword"},
				},
			},
			"pinyin": map[string]any{
				"type":            "text",
				"analyzer":        "dokidoki_pinyin",
				"search_analyzer": "standard",
			},
			"authorAccountId": map[string]any{"type": "keyword"},
			"authorUid":       map[string]any{"type": "long"},
			"partition":       map[string]any{"type": "keyword"},
			"subPartition":    map[string]any{"type": "keyword"},
			"hasSubtitles":    map[string]any{"type": "boolean"},
			"durationSeconds": map[string]any{"type": "double"},
			"views":           map[string]any{"type": "long"},
			"danmakuCount":    map[string]any{"type": "long"},
			"favoriteCount":   map[string]any{"type": "long"},
			"hotScore":        map[string]any{"type": "double"},
			"publishedAt":     map[string]any{"type": "long"},
			"embedding": map[string]any{
				"type":       "dense_vector",
				"index":      true,
				"similarity": "cosine",
			},
			"imageHash": map[string]any{"type": "keyword"},
			"extra":     map[string]any{"type": "object", "enabled": false},
		},
	}
}

func buildFilters(q search.Query) []any {
	var filters []any
	if len(q.Kinds) > 0 {
		kinds := make([]string, 0, len(q.Kinds))
		for _, k := range q.Kinds {
			if trimmed := strings.TrimSpace(k); trimmed != "" {
				kinds = append(kinds, trimmed)
			}
		}
		if len(kinds) > 0 {
			filters = append(filters, map[string]any{"terms": map[string]any{"kind": kinds}})
		}
	}
	if q.AuthorUID != nil {
		filters = append(filters, map[string]any{"term": map[string]any{"authorUid": *q.AuthorUID}})
	}
	if p := strings.TrimSpace(q.Partition); p != "" {
		filters = append(filters, map[string]any{"term": map[string]any{"partition": p}})
	}
	if sp := strings.TrimSpace(q.SubPartition); sp != "" {
		filters = append(filters, map[string]any{"term": map[string]any{"subPartition": sp}})
	}
	if q.HasSubtitles != nil {
		filters = append(filters, map[string]any{"term": map[string]any{"hasSubtitles": *q.HasSubtitles}})
	}
	if q.MinDuration != nil || q.MaxDuration != nil {
		rng := map[string]any{}
		if q.MinDuration != nil {
			rng["gte"] = *q.MinDuration
		}
		if q.MaxDuration != nil {
			rng["lte"] = *q.MaxDuration
		}
		filters = append(filters, map[string]any{"range": map[string]any{"durationSeconds": rng}})
	}
	if q.PublishedFrom != nil || q.PublishedTo != nil {
		rng := map[string]any{}
		if q.PublishedFrom != nil {
			rng["gte"] = *q.PublishedFrom
		}
		if q.PublishedTo != nil {
			rng["lte"] = *q.PublishedTo
		}
		filters = append(filters, map[string]any{"range": map[string]any{"publishedAt": rng}})
	}
	return filters
}

func buildLexicalQuery(q search.Query, filters []any) map[string]any {
	var must []any
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		must = append(must, map[string]any{
			"multi_match": map[string]any{
				"query":     kw,
				"fields":    []string{"title^4", "tags^3", "pinyin^2", "body"},
				"type":      "best_fields",
				"fuzziness": "AUTO",
			},
		})
	}
	for _, phrase := range q.ExactPhrases {
		if trimmed := strings.TrimSpace(phrase); trimmed != "" {
			must = append(must, map[string]any{
				"multi_match": map[string]any{
					"query":  trimmed,
					"fields": []string{"title^3", "tags^2", "body"},
					"type":   "phrase",
				},
			})
		}
	}

	var mustNot []any
	for _, term := range q.ExcludeTerms {
		if trimmed := strings.TrimSpace(term); trimmed != "" {
			mustNot = append(mustNot, map[string]any{
				"multi_match": map[string]any{
					"query":  trimmed,
					"fields": []string{"title", "tags", "body"},
				},
			})
		}
	}

	boolClause := map[string]any{}
	if len(must) > 0 {
		boolClause["must"] = must
	} else {
		boolClause["must"] = []any{map[string]any{"match_all": map[string]any{}}}
	}
	if len(filters) > 0 {
		boolClause["filter"] = filters
	}
	if len(mustNot) > 0 {
		boolClause["must_not"] = mustNot
	}
	return map[string]any{"bool": boolClause}
}

func buildSort(sortBy string) []any {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "views":
		return []any{
			map[string]any{"views": map[string]any{"order": "desc"}},
			map[string]any{"publishedAt": map[string]any{"order": "desc"}},
		}
	case "latest":
		return []any{
			map[string]any{"publishedAt": map[string]any{"order": "desc"}},
		}
	case "danmaku":
		return []any{
			map[string]any{"danmakuCount": map[string]any{"order": "desc"}},
			map[string]any{"publishedAt": map[string]any{"order": "desc"}},
		}
	case "favorites":
		return []any{
			map[string]any{"favoriteCount": map[string]any{"order": "desc"}},
			map[string]any{"publishedAt": map[string]any{"order": "desc"}},
		}
	default:
		return nil
	}
}

func hitFromResponse(raw searchResponseHit) search.Hit {
	snippet := ""
	if frags := raw.Highlight["body"]; len(frags) > 0 {
		snippet = frags[0]
	} else if frags := raw.Highlight["title"]; len(frags) > 0 {
		snippet = frags[0]
	}
	return search.Hit{
		ID:          raw.Source.ID,
		Kind:        raw.Source.Kind,
		Score:       raw.Score,
		Title:       raw.Source.Title,
		Snippet:     snippet,
		AuthorUID:   raw.Source.AuthorUID,
		PublishedAt: raw.Source.PublishedAt,
		Extra:       raw.Source.Extra,
	}
}

func toSearchResult(resp searchResponse) search.SearchResult {
	hits := make([]search.Hit, 0, len(resp.Hits.Hits))
	for _, raw := range resp.Hits.Hits {
		hits = append(hits, hitFromResponse(raw))
	}
	return search.SearchResult{
		Hits:   hits,
		Total:  resp.Hits.Total.Value,
		TookMs: resp.Took,
	}
}

func sliceSearchResult(res search.SearchResult, from, size int) search.SearchResult {
	if from >= len(res.Hits) {
		res.Hits = []search.Hit{}
		return res
	}
	end := min(from+size, len(res.Hits))
	res.Hits = slices.Clone(res.Hits[from:end])
	return res
}

func fuseRRF(lexResp, vecResp searchResponse, alpha float64, from, pageSize int) search.SearchResult {
	type candidate struct {
		hit   search.Hit
		score float64
	}
	merged := make(map[string]*candidate, len(lexResp.Hits.Hits)+len(vecResp.Hits.Hits))
	keyOf := func(raw searchResponseHit) string {
		if raw.Source.Kind != "" && raw.Source.ID != "" {
			return compositeDocID(raw.Source.Kind, raw.Source.ID)
		}
		return raw.ID
	}

	for rank, raw := range lexResp.Hits.Hits {
		k := keyOf(raw)
		contrib := (1.0 - alpha) / (rrfConstantK + float64(rank+1))
		if existing, ok := merged[k]; ok {
			existing.score += contrib
		} else {
			merged[k] = &candidate{hit: hitFromResponse(raw), score: contrib}
		}
	}
	for rank, raw := range vecResp.Hits.Hits {
		k := keyOf(raw)
		contrib := alpha / (rrfConstantK + float64(rank+1))
		if existing, ok := merged[k]; ok {
			existing.score += contrib
		} else {
			merged[k] = &candidate{hit: hitFromResponse(raw), score: contrib}
		}
	}

	ranked := make([]search.Hit, 0, len(merged))
	for _, c := range merged {
		h := c.hit
		h.Score = c.score
		ranked = append(ranked, h)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Score != ranked[j].Score {
			return ranked[i].Score > ranked[j].Score
		}
		if ranked[i].PublishedAt != ranked[j].PublishedAt {
			return ranked[i].PublishedAt > ranked[j].PublishedAt
		}
		return ranked[i].ID < ranked[j].ID
	})

	total := max(lexResp.Hits.Total.Value, int64(len(ranked)))
	return sliceSearchResult(search.SearchResult{
		Hits:   ranked,
		Total:  total,
		TookMs: lexResp.Took + vecResp.Took,
	}, from, pageSize)
}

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
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

// MeiliClient implements search.IndexClient over Meilisearch v1 HTTP APIs.
type MeiliClient struct {
	endpoints []string
	indexName string
	apiKey    string
	http      *http.Client
	gate      dependency.Gate
	rr        atomic.Uint64
}

func NewMeili(endpoints []string, indexName, apiKey string, httpClient *http.Client, gate dependency.Gate) *MeiliClient {
	if indexName == "" {
		indexName = DefaultIndexName
	}
	clean := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		if trimmed := strings.TrimRight(strings.TrimSpace(ep), "/"); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	return &MeiliClient{
		endpoints: clean,
		indexName: indexName,
		apiKey:    strings.TrimSpace(apiKey),
		http:      httpClient,
		gate:      gate,
	}
}

func (m *MeiliClient) Enabled() bool {
	return len(m.endpoints) > 0 && m.http != nil
}

func safeMeiliDocID(kind, id string) string {
	raw := strings.TrimSpace(kind) + "__" + strings.TrimSpace(id)
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func (m *MeiliClient) EnsureSchema(ctx context.Context, synonyms []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.Enabled() {
		return ErrDisabled
	}

	status, err := m.doJSON(ctx, http.MethodPost, "/indexes", map[string]any{
		"uid":        m.indexName,
		"primaryKey": "_docId",
	}, nil)
	if err != nil && status != http.StatusConflict {
		return err
	}

	settingsBody := map[string]any{
		"searchableAttributes": []string{"title", "tags", "pinyin", "body"},
		"filterableAttributes": []string{"kind", "authorUid", "partition", "subPartition", "hasSubtitles", "durationSeconds", "publishedAt"},
		"sortableAttributes":   []string{"views", "publishedAt", "danmakuCount", "favoriteCount", "hotScore"},
	}
	if synMap := parseSynonymRules(synonyms); len(synMap) > 0 {
		settingsBody["synonyms"] = synMap
	}
	_, err = m.doJSON(ctx, http.MethodPatch, "/indexes/"+url.PathEscape(m.indexName)+"/settings", settingsBody, nil)
	return err
}

type meiliDoc struct {
	DocID string `json:"_docId"`
	search.Document
}

func (m *MeiliClient) Upsert(ctx context.Context, doc search.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(doc.Kind) == "" || strings.TrimSpace(doc.ID) == "" {
		return ErrInvalidDocument
	}
	if strings.TrimSpace(doc.Pinyin) == "" {
		doc.Pinyin = BuildPinyin(doc.Title, doc.Tags)
	}
	payload := []meiliDoc{{
		DocID:    safeMeiliDocID(doc.Kind, doc.ID),
		Document: doc,
	}}
	_, err := m.doJSON(ctx, http.MethodPost, "/indexes/"+url.PathEscape(m.indexName)+"/documents", payload, nil)
	return err
}

func (m *MeiliClient) Delete(ctx context.Context, kind, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(kind) == "" || strings.TrimSpace(id) == "" {
		return ErrInvalidDocument
	}
	path := fmt.Sprintf("/indexes/%s/documents/%s", url.PathEscape(m.indexName), url.PathEscape(safeMeiliDocID(kind, id)))
	status, err := m.doJSON(ctx, http.MethodDelete, path, nil, nil)
	if status == http.StatusNotFound {
		return nil
	}
	return err
}

type meiliSearchResp struct {
	Hits               []meiliHit `json:"hits"`
	EstimatedTotalHits int64      `json:"estimatedTotalHits"`
	TotalHits          int64      `json:"totalHits"`
	ProcessingTimeMs   int64      `json:"processingTimeMs"`
}

type meiliHit struct {
	ID           string            `json:"id"`
	Kind         string            `json:"kind"`
	Title        string            `json:"title"`
	AuthorUID    int64             `json:"authorUid"`
	PublishedAt  int64             `json:"publishedAt"`
	Extra        map[string]any    `json:"extra"`
	RankingScore float64           `json:"_rankingScore"`
	Formatted    map[string]string `json:"_formatted"`
}

func (m *MeiliClient) Search(ctx context.Context, q search.Query) (search.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return search.SearchResult{}, err
	}
	if !m.Enabled() {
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
	offset := (page - 1) * pageSize

	queryParts := make([]string, 0, 1+len(q.ExactPhrases)+len(q.ExcludeTerms))
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		queryParts = append(queryParts, kw)
	}
	for _, phrase := range q.ExactPhrases {
		if trimmed := strings.TrimSpace(phrase); trimmed != "" {
			queryParts = append(queryParts, strconv.Quote(trimmed))
		}
	}
	for _, ex := range q.ExcludeTerms {
		if trimmed := strings.TrimSpace(ex); trimmed != "" {
			queryParts = append(queryParts, "-"+trimmed)
		}
	}

	reqBody := map[string]any{
		"q":                     strings.Join(queryParts, " "),
		"offset":                offset,
		"limit":                 pageSize,
		"attributesToHighlight": []string{"title", "body"},
		"highlightPreTag":       "<em>",
		"highlightPostTag":      "</em>",
		"showRankingScore":      true,
	}
	if filters := buildMeiliFilters(q); len(filters) > 0 {
		reqBody["filter"] = filters
	}
	if sorts := buildMeiliSort(q.SortBy); len(sorts) > 0 {
		reqBody["sort"] = sorts
	}

	var resp meiliSearchResp
	if _, err := m.doJSON(ctx, http.MethodPost, "/indexes/"+url.PathEscape(m.indexName)+"/search", reqBody, &resp); err != nil {
		return search.SearchResult{}, err
	}

	hits := make([]search.Hit, 0, len(resp.Hits))
	for _, raw := range resp.Hits {
		snippet := ""
		if raw.Formatted != nil {
			if b := raw.Formatted["body"]; b != "" {
				snippet = b
			} else if t := raw.Formatted["title"]; t != "" {
				snippet = t
			}
		}
		hits = append(hits, search.Hit{
			ID:          raw.ID,
			Kind:        raw.Kind,
			Score:       raw.RankingScore,
			Title:       raw.Title,
			Snippet:     snippet,
			AuthorUID:   raw.AuthorUID,
			PublishedAt: raw.PublishedAt,
			Extra:       raw.Extra,
		})
	}
	total := resp.TotalHits
	if total == 0 {
		total = resp.EstimatedTotalHits
	}
	if total < int64(len(hits)) {
		total = int64(len(hits))
	}
	return search.SearchResult{
		Hits:   hits,
		Total:  total,
		TookMs: resp.ProcessingTimeMs,
	}, nil
}

func (m *MeiliClient) Suggest(ctx context.Context, prefix string, limit int) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !m.Enabled() {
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

	reqBody := map[string]any{
		"q":                    trimmed,
		"limit":                limit * 2,
		"attributesToRetrieve": []string{"title"},
	}
	var resp meiliSearchResp
	if _, err := m.doJSON(ctx, http.MethodPost, "/indexes/"+url.PathEscape(m.indexName)+"/search", reqBody, &resp); err != nil {
		return nil, err
	}
	seen := make(map[string]bool, limit)
	out := make([]string, 0, limit)
	for _, h := range resp.Hits {
		title := strings.TrimSpace(h.Title)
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

func buildMeiliFilters(q search.Query) []string {
	var filters []string
	if len(q.Kinds) > 0 {
		parts := make([]string, 0, len(q.Kinds))
		for _, k := range q.Kinds {
			if t := strings.TrimSpace(k); t != "" {
				parts = append(parts, fmt.Sprintf("kind = %s", strconv.Quote(t)))
			}
		}
		if len(parts) > 0 {
			filters = append(filters, "("+strings.Join(parts, " OR ")+")")
		}
	}
	if q.AuthorUID != nil {
		filters = append(filters, fmt.Sprintf("authorUid = %d", *q.AuthorUID))
	}
	if p := strings.TrimSpace(q.Partition); p != "" {
		filters = append(filters, fmt.Sprintf("partition = %s", strconv.Quote(p)))
	}
	if sp := strings.TrimSpace(q.SubPartition); sp != "" {
		filters = append(filters, fmt.Sprintf("subPartition = %s", strconv.Quote(sp)))
	}
	if q.HasSubtitles != nil {
		filters = append(filters, fmt.Sprintf("hasSubtitles = %t", *q.HasSubtitles))
	}
	if q.MinDuration != nil {
		filters = append(filters, fmt.Sprintf("durationSeconds >= %v", *q.MinDuration))
	}
	if q.MaxDuration != nil {
		filters = append(filters, fmt.Sprintf("durationSeconds <= %v", *q.MaxDuration))
	}
	if q.PublishedFrom != nil {
		filters = append(filters, fmt.Sprintf("publishedAt >= %d", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		filters = append(filters, fmt.Sprintf("publishedAt <= %d", *q.PublishedTo))
	}
	return filters
}

func buildMeiliSort(sortBy string) []string {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "views":
		return []string{"views:desc", "publishedAt:desc"}
	case "latest":
		return []string{"publishedAt:desc"}
	case "danmaku":
		return []string{"danmakuCount:desc", "publishedAt:desc"}
	case "favorites":
		return []string{"favoriteCount:desc", "publishedAt:desc"}
	default:
		return nil
	}
}

func (m *MeiliClient) doJSON(ctx context.Context, method, path string, body any, out any) (int, error) {
	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, m.gate)
	if err != nil {
		return 0, err
	}
	upstreamFailure := false
	var opErr error
	defer func() {
		finish(upstreamFailure && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			opErr = fmt.Errorf("%w: marshal request: %v", ErrUpstream, err)
			return 0, opErr
		}
	}

	n := len(m.endpoints)
	start := int(m.rr.Add(1)-1) % n
	var lastErr error
	var lastStatus int

	for attempt := 0; attempt < n; attempt++ {
		if err := gatedCtx.Err(); err != nil {
			opErr = err
			return 0, err
		}
		base := m.endpoints[(start+attempt)%n]
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(gatedCtx, method, base+path, reader)
		if err != nil {
			opErr = fmt.Errorf("%w: build request: %v", ErrUpstream, err)
			return 0, opErr
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Accept", "application/json")
		if m.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+m.apiKey)
		}

		resp, err := m.http.Do(req)
		if err != nil {
			lastErr = transport.HTTPFailure(err, fmt.Errorf("%w: %v", ErrUpstream, err))
			if errors.Is(lastErr, context.Canceled) {
				opErr = lastErr
				return 0, lastErr
			}
			upstreamFailure = true
			continue
		}

		lastStatus = resp.StatusCode
		retryable := resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout
		if retryable && attempt+1 < n {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
			_ = resp.Body.Close() // Drain retryable node response before failing over.
			upstreamFailure = true
			lastErr = fmt.Errorf("%w: status %d", ErrUpstream, resp.StatusCode)
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
			_ = resp.Body.Close() // Drain non-2xx response before returning error.
			if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
				upstreamFailure = true
			}
			opErr = fmt.Errorf("%w: status %d", ErrUpstream, resp.StatusCode)
			return resp.StatusCode, opErr
		}

		if out != nil && method != http.MethodHead {
			decErr := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out)
			_ = resp.Body.Close() // Close response body after bounded decode.
			if decErr != nil {
				upstreamFailure = true
				opErr = fmt.Errorf("%w: decode response: %v", ErrUpstream, decErr)
				return resp.StatusCode, opErr
			}
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
			_ = resp.Body.Close() // Close response body for write/delete acknowledgments.
		}

		upstreamFailure = false
		return resp.StatusCode, nil
	}

	if lastErr == nil {
		lastErr = ErrUpstream
	}
	opErr = lastErr
	return lastStatus, lastErr
}

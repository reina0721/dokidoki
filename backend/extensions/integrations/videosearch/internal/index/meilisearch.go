package index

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
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
)

const defaultMeiliVideoIndex = "dokidoki_videos"

// MeiliVideoIndex implements CandidateReader and ProjectionWriter over Meilisearch v1 HTTP APIs.
type MeiliVideoIndex struct {
	endpoints []string
	indexName string
	apiKey    string
	http      *http.Client
	gate      dependency.Gate
	rr        atomic.Uint64
}

func NewMeiliVideoIndex(endpoints []string, indexName, apiKey string, httpClient *http.Client, gate dependency.Gate) *MeiliVideoIndex {
	if strings.TrimSpace(indexName) == "" {
		indexName = defaultMeiliVideoIndex
	}
	clean := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		if trimmed := strings.TrimRight(strings.TrimSpace(ep), "/"); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	return &MeiliVideoIndex{
		endpoints: clean,
		indexName: strings.TrimSpace(indexName),
		apiKey:    strings.TrimSpace(apiKey),
		http:      httpClient,
		gate:      gate,
	}
}

func (m *MeiliVideoIndex) Enabled() bool {
	return len(m.endpoints) > 0 && m.http != nil
}

func (m *MeiliVideoIndex) CandidateReader() api.CandidateReader   { return meiliCandidateView{m} }
func (m *MeiliVideoIndex) ProjectionWriter() api.ProjectionWriter { return meiliProjectionView{m} }

type meiliCandidateView struct{ idx *MeiliVideoIndex }

func (v meiliCandidateView) Enabled() bool { return v.idx.Enabled() }
func (v meiliCandidateView) Candidates(ctx context.Context, in api.Query) (api.Candidates, error) {
	return v.idx.search(ctx, in.Keyword)
}

type meiliProjectionView struct{ idx *MeiliVideoIndex }

func (v meiliProjectionView) Enabled() bool { return v.idx.Enabled() }
func (v meiliProjectionView) Publish(ctx context.Context, p api.Projection) error {
	return v.idx.publish(ctx, p)
}
func (v meiliProjectionView) Delete(ctx context.Context, id int64) error {
	return v.idx.deleteDoc(ctx, id)
}

func (m *MeiliVideoIndex) search(ctx context.Context, keyword string) (api.Candidates, error) {
	if !m.Enabled() {
		return api.Candidates{}, errors.New("video search is unconfigured")
	}
	var resp struct {
		Hits []struct {
			VideoID *int64 `json:"videoId"`
		} `json:"hits"`
	}
	payload := map[string]any{
		"q":                    keyword,
		"limit":                embeddedMaxResults,
		"attributesToRetrieve": []string{"videoId"},
	}
	if _, err := m.doJSON(ctx, http.MethodPost, "/indexes/"+url.PathEscape(m.indexName)+"/search", payload, &resp); err != nil {
		return api.Candidates{}, err
	}
	ids := make([]int64, 0, len(resp.Hits))
	seen := map[int64]bool{}
	for _, hit := range resp.Hits {
		if hit.VideoID != nil && !seen[*hit.VideoID] {
			seen[*hit.VideoID] = true
			ids = append(ids, *hit.VideoID)
		}
	}
	return api.Candidates{IDs: ids}, nil
}

func (m *MeiliVideoIndex) publish(ctx context.Context, p api.Projection) error {
	if !m.Enabled() {
		return errors.New("video search is unconfigured")
	}
	doc := map[string]any{"videoId": p.VideoID}
	if p.Title != nil {
		doc["title"] = p.Title
	}
	if p.Description != nil {
		doc["description"] = p.Description
	}
	if p.Category != nil {
		doc["videoCategory"] = p.Category
	}
	if p.Tags != nil {
		doc["videoTagList"] = p.Tags
	}
	path := "/indexes/" + url.PathEscape(m.indexName) + "/documents?primaryKey=videoId"
	_, err := m.doJSON(ctx, http.MethodPost, path, []map[string]any{doc}, nil)
	return err
}

func (m *MeiliVideoIndex) deleteDoc(ctx context.Context, id int64) error {
	if !m.Enabled() {
		return errors.New("video search is unconfigured")
	}
	path := "/indexes/" + url.PathEscape(m.indexName) + "/documents/" + strconv.FormatInt(id, 10)
	status, err := m.doJSON(ctx, http.MethodDelete, path, nil, nil)
	if status == http.StatusNotFound {
		return nil
	}
	return err
}

func (m *MeiliVideoIndex) doJSON(ctx context.Context, method, path string, body any, out any) (int, error) {
	work, finish, err := dependency.Begin(ctx, m.gate)
	if err != nil {
		return 0, err
	}
	upstream := true
	var opErr error
	defer func() { finish(upstream && opErr != nil && ctx.Err() == nil) }()

	var data []byte
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			upstream = false
			opErr = err
			return 0, err
		}
	}

	n := len(m.endpoints)
	start := int(m.rr.Add(1)-1) % n
	var lastErr error
	var lastStatus int

	for attempt := 0; attempt < n; attempt++ {
		if err := work.Err(); err != nil {
			opErr = err
			return 0, err
		}
		base := m.endpoints[(start+attempt)%n]
		var reader io.Reader
		if data != nil {
			reader = bytes.NewReader(data)
		}
		req, err := http.NewRequestWithContext(work, method, base+path, reader)
		if err != nil {
			opErr = err
			return 0, err
		}
		if data != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Accept", "application/json")
		if m.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+m.apiKey)
		}
		resp, err := m.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		lastStatus = resp.StatusCode
		if (resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout) && attempt+1 < n {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<20))
			_ = resp.Body.Close() // Drain retryable response before failing over.
			lastErr = fmt.Errorf("video search HTTP %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<20))
			_ = resp.Body.Close() // Drain non-2xx error response before returning.
			opErr = fmt.Errorf("video search HTTP %d", resp.StatusCode)
			return resp.StatusCode, opErr
		}
		if out != nil {
			decErr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
			_ = resp.Body.Close() // Close body after bounded JSON decode.
			if decErr != nil {
				opErr = decErr
				return resp.StatusCode, decErr
			}
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<20))
			_ = resp.Body.Close() // Close body for acknowledgment responses.
		}
		return resp.StatusCode, nil
	}
	if lastErr == nil {
		lastErr = errors.New("video search upstream failed")
	}
	opErr = lastErr
	return lastStatus, lastErr
}

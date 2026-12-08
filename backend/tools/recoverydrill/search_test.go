//go:build recoverydrill

package recoverydrill

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// This loopback peer holds only IDs and exercises the production Elasticsearch
// HTTP contract. It cannot forward requests to a cluster or another service.
type searchState struct {
	mu  sync.Mutex
	ids map[int64]bool
}

func localSearch(t testing.TB, secret string) (*searchState, map[string]string) {
	t.Helper()
	docs := map[int64]bool{4: true, 5: true, 88: true}
	state := &searchState{ids: docs}
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "drill" || p != secret {
			w.WriteHeader(403)
			return
		}
		state.mu.Lock()
		defer state.mu.Unlock()
		switch {
		case r.Method == "POST" && r.URL.Path == "/drill/_search":
			ids := make([]int64, 0, len(docs))
			for id := range docs {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			hits := make([]any, 0, len(ids))
			for _, id := range ids {
				hits = append(hits, map[string]any{"_source": map[string]any{"kvid": id}})
			}
			json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"hits": hits}})
		case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/drill/_doc/") && r.URL.Query().Get("refresh") == "true":
			id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/drill/_doc/"), 10, 64)
			var body struct{ KVID int64 }
			if err != nil || json.NewDecoder(r.Body).Decode(&body) != nil || body.KVID != id {
				w.WriteHeader(400)
				return
			}
			docs[id] = true
			fmt.Fprint(w, `{"result":"updated"}`)
		case r.Method == "POST" && r.URL.Path == "/drill/_delete_by_query" && r.URL.Query().Get("refresh") == "true":
			var q struct {
				Query struct{ Term struct{ KVID int64 } }
			}
			if json.NewDecoder(r.Body).Decode(&q) != nil {
				w.WriteHeader(400)
				return
			}
			n := 0
			if docs[q.Query.Term.KVID] {
				delete(docs, q.Query.Term.KVID)
				n = 1
			}
			fmt.Fprintf(w, `{"deleted":%d}`, n)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(peer.Close)
	return state, map[string]string{"VIDEO_SEARCH_ENDPOINTS": peer.URL, "VIDEO_SEARCH_TARGET": "drill", "VIDEO_SEARCH_SHARED_USER": "drill", "VIDEO_SEARCH_SHARED_PASSWORD": secret}
}

func rebuildSearch(t testing.TB, db *mongo.Database, s *fixtures.Server, peer *searchState, token string) {
	t.Helper()
	peer.mu.Lock()
	clear(peer.ids)
	peer.mu.Unlock() // Start a new isolated search index.
	cur, err := db.Collection("videos").Find(t.Context(), bson.M{"pendingReview": false})
	require(t, err, "enumerate authoritative public videos")
	for cur.Next(t.Context()) {
		var id struct {
			Video int64 `bson:"videoId"`
		}
		require(t, cur.Decode(&id), "read public video ID")
		code, body := readWire(t, s, fmt.Sprintf("/api/v1/videos/%d", id.Video), token)
		data, ok := body["data"].(map[string]any)
		if code != http.StatusOK || !ok || data["videoId"] != float64(id.Video) {
			t.Fatal("existing public video is unreachable via v1 API", code)
		}
		peer.mu.Lock()
		peer.ids[id.Video] = true
		peer.mu.Unlock()
	}
	require(t, cur.Err(), "public video inventory")
	require(t, cur.Close(t.Context()), "close public video cursor")
	peer.mu.Lock()
	defer peer.mu.Unlock()
	if len(peer.ids) != 1 || !peer.ids[4] {
		t.Fatal("rebuilt search peer differs from authoritative public set")
	}
}

func readWire(t testing.TB, s *fixtures.Server, path, token string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+path, nil)
	require(t, err, "build HTTPS request")
	if token != "" {
		fixtures.SetSession(req, token)
	}
	resp, err := s.Client().Do(req)
	require(t, err, "loopback HTTPS request")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	var body map[string]any
	require(t, json.NewDecoder(resp.Body).Decode(&body), "decode HTTPS body")
	return resp.StatusCode, body
}

func verifyService(t testing.TB, s *fixtures.Server, token string) {
	t.Helper()
	if code, j := readWire(t, s, "/readyz", ""); code != http.StatusOK || j["status"] != "ready" {
		t.Fatal("restored readiness failed")
	}
	if code, j := readWire(t, s, "/api/v1/admin/rbac/permissions?page=1&query=drill", token); code != http.StatusOK {
		t.Fatal("restored session/role/permission inventory failed", code)
	} else {
		meta, _ := j["meta"].(map[string]any)
		page, _ := meta["page"].(map[string]any)
		if page["total"] != float64(1) {
			t.Fatal("restored permission inventory count mismatch", page)
		}
	}
	if code, _ := readWire(t, s, "/api/v1/admin/rbac/permissions?page=1&query=drill", ""); code != http.StatusUnauthorized {
		t.Fatal("anonymous role access changed", code)
	}
	code, j := readWire(t, s, "/api/v1/videos?query=drill", "")
	videos, ok := j["data"].([]any)
	if code != http.StatusOK || !ok || len(videos) != 1 {
		t.Fatal("public search cardinality changed", code)
	}
	item, ok := videos[0].(map[string]any)
	if !ok || item["videoId"] != float64(4) {
		t.Fatal("search exposed a private, removed or unknown video")
	}
}

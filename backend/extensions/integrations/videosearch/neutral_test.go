package videosearch_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
)

func TestNeutralPortsPreserveSearchAndProjectionWire(t *testing.T) {
	var reads, writes atomic.Int32
	peer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ := r.BasicAuth()
		switch {
		case r.Method == "POST" && r.URL.Path == "/fixture/_search" && user == "reader":
			reads.Add(1)
			var query struct {
				Query struct {
					SimpleQueryString struct{ Query string } `json:"simple_query_string"`
				}
				Source []string `json:"_source"`
			}
			if err := json.NewDecoder(r.Body).Decode(&query); err != nil || query.Query.SimpleQueryString.Query != "needle" || !slices.Equal(query.Source, []string{"videoId"}) {
				t.Error("incorrect search request", query, err)
			}
			fmt.Fprint(w, `{"hits":{"hits":[{"_source":{"videoId":8}},{"_source":{}},{"_source":{"videoId":3}},{"_source":{"videoId":8}}]}}`)
		case r.Method == "PUT" && r.URL.Path == "/fixture/_doc/41" && r.URL.Query().Get("refresh") == "true" && user == "writer":
			writes.Add(1)
			var fields map[string]json.RawMessage
			expected := map[string]json.RawMessage{"videoId": json.RawMessage("41"), "title": json.RawMessage("null"), "videoCategory": json.RawMessage(`{"id":7}`), "videoTagList": json.RawMessage("[]")}
			if err := json.NewDecoder(r.Body).Decode(&fields); err != nil || !reflect.DeepEqual(fields, expected) {
				t.Error("projection changed absent, null or array fields", fields, err)
			}
			fmt.Fprint(w, `{"result":"created"}`)
		default:
			t.Error("unexpected protocol or principal", r.Method, r.URL.Path, user)
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer peer.Close()
	cfg, err := videosearch.LoadAccess(t.Context(), section{"VIDEO_SEARCH_ENDPOINTS": peer.URL, "VIDEO_SEARCH_TARGET": "fixture", "VIDEO_SEARCH_READ_USER": "reader", "VIDEO_SEARCH_READ_PASSWORD": "read-fixture", "VIDEO_SEARCH_WRITE_USER": "writer", "VIDEO_SEARCH_WRITE_PASSWORD": "write-fixture"})
	if err != nil {
		t.Fatal(err)
	}
	ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: peer.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ports.Candidates.(api.ProjectionWriter); ok {
		t.Fatal("reader exposes index writes")
	}
	if _, ok := ports.Projections.(api.CandidateReader); ok {
		t.Fatal("writer exposes search")
	}
	result, err := ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "needle"})
	if err != nil || !slices.Equal(result.IDs, []int64{8, 3}) {
		t.Fatal(result, err)
	}
	err = ports.Projections.Publish(t.Context(), api.Projection{VideoID: 41, Title: json.RawMessage("null"), Category: json.RawMessage(`{"id":7}`), Tags: json.RawMessage("[]")})
	if err != nil || reads.Load() != 1 || writes.Load() != 1 {
		t.Fatal(reads.Load(), writes.Load(), err)
	}
}

package index

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
)

func TestSearchIndexProtocol(t *testing.T) {
	mode := "ok"
	calls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "api" || pass != "test" {
			t.Error("missing credentials")
		}
		calls++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/catalog/_search":
			wantQuery := map[string]any{
				"simple_query_string": map[string]any{
					"query":            "星",
					"fields":           []any{"title^3", "videoTagList^2", "description"},
					"default_operator": "and",
				},
			}
			if r.Method != "POST" || !reflect.DeepEqual(body["query"], wantQuery) {
				t.Error(body)
			}
			if mode == "timeout" {
				fmt.Fprint(w, `{"timed_out":true,"hits":{"hits":[]}}`)
				return
			}
			fmt.Fprint(w, `{"hits":{"hits":[{"_source":{"videoId":7}},{"_source":{"videoId":2}},{"_source":{"videoId":7}}]}}`)
		case "/catalog/_doc/7":
			if r.Method != "PUT" || r.URL.Query().Get("refresh") != "true" || body["videoId"] != float64(7) {
				t.Error(r.Method, body)
			}
			fmt.Fprint(w, `{"result":"updated"}`)
		case "/catalog/_delete_by_query":
			if r.Method != "POST" || r.URL.Query().Get("refresh") != "true" || !reflect.DeepEqual(body["query"], map[string]any{"term": map[string]any{"videoId": float64(7)}}) {
				t.Error(body)
			}
			if mode == "error" {
				fmt.Fprint(w, `{"deleted":1,"failures":[{}]}`)
				return
			}
			fmt.Fprint(w, `{"deleted":2,"failures":[]}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer provider.Close()
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer unavailable.Close()
	s := New("catalog", transport.New(unavailable.URL+","+provider.URL, "api", "test", nil))
	ctx := context.Background()
	ids, err := s.Search(ctx, "星")
	if err != nil || !reflect.DeepEqual(ids, []int64{7, 2}) {
		t.Fatal(ids, err)
	}
	if err = s.Put(ctx, 7, map[string]any{"videoId": 7}); err != nil {
		t.Fatal(err)
	}
	if err = s.Delete(ctx, 7); err != nil {
		t.Fatal(err)
	}
	mode = "timeout"
	if _, err = s.Search(ctx, "星"); err == nil {
		t.Fatal("accepted timed-out hits")
	}
	mode = "error"
	if s.Delete(ctx, 7) == nil {
		t.Fatal("accepted partial deletion")
	}
	if calls != 5 {
		t.Fatal(calls)
	}
}

func TestMutationRequiresCompleteAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		op, response string
		success      bool
	}{
		{"put", `{"result":"created"}`, true}, {"put", `{"result":"updated"}`, true}, {"put", `{"result":"noop"}`, true},
		{"put", `{"result":"missing"}`, false}, {"put", `{}`, false},
		{"delete", `{"deleted":0}`, true}, {"delete", `{"deleted":2,"failures":[]}`, true},
		{"delete", `{}`, false}, {"delete", `{"deleted":1,"timed_out":true}`, false}, {"delete", `{"deleted":1,"failures":[{}]}`, false},
	} {
		t.Run(tc.op+" "+tc.response, func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Query().Get("refresh") != "true" {
					t.Error("missing refresh")
				}
				fmt.Fprint(w, tc.response)
			}))
			defer server.Close()
			idx := New("old-index", transport.New(server.URL, "user", "test", server.Client().Transport))
			var err error
			if tc.op == "put" {
				err = idx.Put(t.Context(), 9, map[string]any{"videoId": 9})
			} else {
				err = idx.Delete(t.Context(), 9)
			}
			if (err == nil) != tc.success || calls != 1 {
				t.Errorf("calls %d, err %v", calls, err)
			}
		})
	}
}

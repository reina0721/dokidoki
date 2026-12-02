package index

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/transport"
)

func TestResolveExistingVideoIndex(t *testing.T) {
	for _, tc := range []struct{ name, matches, want string }{
		{"existing index", `{"indices":[{"name":"search-example-video-elasticsearch"}]}`, "search-example-video-elasticsearch"},
		{"existing alias", `{"aliases":[{"name":"search-example-video-elasticsearch"}]}`, "search-example-video-elasticsearch"},
		{"empty cluster", `{"indices":[],"aliases":[]}`, "search-dokidoki-video-elasticsearch"},
		{"ambiguous indices", `{"indices":[{"name":"one"},{"name":"two"}]}`, ""},
		{"index and alias", `{"indices":[{"name":"one"}],"aliases":[{"name":"two"}]}`, ""},
		{"unknown shape", `{"other":[]}`, ""},
		{"missing name", `{"aliases":[{}]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" || r.URL.Path != "/_resolve/index/search-*-video-elasticsearch" {
					t.Error(r.Method, r.URL.Path)
				}
				fmt.Fprint(w, tc.matches)
			}))
			defer server.Close()
			s := New("", transport.New(server.URL, "user", "pass", nil))
			name, _, err := s.indexName(t.Context())
			if name != tc.want || (err != nil) != (tc.want == "") {
				t.Fatal(name, err)
			}
			if err == nil {
				if _, _, err = s.indexName(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			if calls != 1 {
				t.Fatal("metadata requests", calls)
			}
		})
	}
}

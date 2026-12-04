package index

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
)

func TestSearchReadsOnlyOrderedVideoIDs(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		want           []int64
		fails          bool
	}{
		{"missing and repeated hits", `{"hits":{"hits":[{"_source":{"videoId":8}},{},{"_source":{"videoId":0}},{"_source":{"videoId":8}}]}}`, []int64{8, 0}, false},
		{"no hits", `{"hits":{"hits":[]}}`, []int64{}, false},
		{"upstream timeout", `{"timed_out":true,"hits":{"hits":[]}}`, nil, true},
		{"missing hit container", `{}`, nil, true},
		{"malformed response", `{"hits":`, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				user, pass, ok := r.BasicAuth()
				if !ok || user != "api" || pass != "test" || r.Method != http.MethodPost || r.URL.Path != "/catalog/_search" {
					t.Errorf("unexpected upstream request")
				}
				var query map[string]any
				if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
					t.Error(err)
					return
				}
				want := map[string]any{
					"_source": []any{"videoId"},
					"size":    float64(200),
					"query": map[string]any{
						"simple_query_string": map[string]any{
							"query":            "星",
							"fields":           []any{"title^3", "videoTagList^2", "description"},
							"default_operator": "and",
						},
					},
				}
				if !reflect.DeepEqual(query, want) {
					t.Errorf("query = %#v", query)
				}
				fmt.Fprint(w, tc.response)
			}))
			defer srv.Close()
			client := New("catalog", transport.New(srv.URL, "api", "test", nil))
			got, err := client.Search(t.Context(), "星")
			if (err != nil) != tc.fails || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("hits %v, err %v", got, err)
			}
		})
	}
}

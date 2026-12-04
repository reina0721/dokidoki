package compat_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

// TestModernRouterCoverage starts the real serverfull catalog against MongoDB and
// confirms every declared modern /api/v1 and probe route answers OPTIONS with exact Allow methods.
func TestModernRouterCoverage(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	server := fixtures.Start(t, "dev", db)

	paths := make(map[string][]string)
	catalog := serverfull.Catalog()
	for _, m := range catalog.Manifests {
		for _, u := range m.Units {
			if !slices.Contains(catalog.Profile.Selected, u.ID) {
				continue
			}
			for _, c := range u.Contributes {
				if c.Slot != "transport.http.routes" {
					continue
				}
				for _, id := range c.IDs {
					method, p, ok := strings.Cut(id, " ")
					if !ok {
						t.Fatalf("malformed route id %q", id)
					}
					// Replace path templates {param} with concrete sample segments for OPTIONS dispatch.
					sample := samplePath(p)
					paths[sample] = append(paths[sample], method)
					if method == http.MethodGet {
						paths[sample] = append(paths[sample], http.MethodHead)
					}
				}
			}
		}
	}
	for p, methods := range paths {
		slices.Sort(methods)
		methods = slices.Compact(methods)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, server.URL+p, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		actual := strings.Split(resp.Header.Get("Allow"), ", ")
		slices.Sort(actual)
		if resp.StatusCode != http.StatusOK || !slices.Equal(actual, methods) {
			t.Errorf("%s: status=%d Allow=%v, want 200 %v", p, resp.StatusCode, actual, methods)
		}
	}
}

func samplePath(tmpl string) string {
	var out strings.Builder
	for i := 0; i < len(tmpl); {
		if tmpl[i] == '{' {
			end := strings.IndexByte(tmpl[i:], '}')
			if end > 0 {
				out.WriteString("sample")
				i += end + 1
				continue
			}
		}
		out.WriteByte(tmpl[i])
		i++
	}
	return out.String()
}

package compat_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

// TestModernRouterCoverage starts the real serverfull catalog with zero-config
// isolated SQLite and confirms every declared route answers OPTIONS with exact Allow methods.
func TestModernRouterCoverage(t *testing.T) {
	server := fixtures.StartZeroConfig(t, "dev", nil)

	type declaredRoute struct {
		method   string
		template string
	}
	var declared []declaredRoute
	samplePaths := make(map[string]struct{})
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
					declared = append(declared, declaredRoute{method: method, template: p})
					samplePaths[samplePath(p)] = struct{}{}
				}
			}
		}
	}
	for p := range samplePaths {
		var methods []string
		for _, r := range declared {
			if routeTemplateMatches(r.template, p) {
				methods = append(methods, r.method)
				if r.method == http.MethodGet {
					methods = append(methods, http.MethodHead)
				}
			}
		}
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

func routeTemplateMatches(tmpl, concrete string) bool {
	ts := strings.Split(tmpl, "/")
	cs := strings.Split(concrete, "/")
	if len(ts) > 0 && strings.HasPrefix(ts[len(ts)-1], "{") && strings.HasSuffix(ts[len(ts)-1], "...}") {
		if len(cs) < len(ts) {
			return false
		}
		for i := 0; i < len(ts)-1; i++ {
			if !segmentTemplateMatches(ts[i], cs[i]) {
				return false
			}
		}
		for i := len(ts) - 1; i < len(cs); i++ {
			if cs[i] == "" {
				return false
			}
		}
		return true
	}
	if len(ts) != len(cs) {
		return false
	}
	for i := range ts {
		if !segmentTemplateMatches(ts[i], cs[i]) {
			return false
		}
	}
	return true
}

func segmentTemplateMatches(tmplSeg, concreteSeg string) bool {
	openIdx := strings.IndexByte(tmplSeg, '{')
	if openIdx < 0 {
		return tmplSeg == concreteSeg
	}
	closeIdx := strings.IndexByte(tmplSeg[openIdx:], '}')
	if closeIdx <= 0 {
		return tmplSeg == concreteSeg
	}
	closeIdx += openIdx
	prefix := tmplSeg[:openIdx]
	suffix := tmplSeg[closeIdx+1:]
	if !strings.HasPrefix(concreteSeg, prefix) || !strings.HasSuffix(concreteSeg, suffix) {
		return false
	}
	if len(concreteSeg) <= len(prefix)+len(suffix) {
		return false
	}
	return true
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

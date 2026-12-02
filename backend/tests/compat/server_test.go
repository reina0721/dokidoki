package compat_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestRouterCoverage(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	server := fixtures.Start(t, "dev", db)
	want := frozenRouteOwners()
	paths := make(map[string][]string)
	for key := range want {
		method, path, _ := strings.Cut(key, " ")
		paths[path] = append(paths[path], method)
		if method == "GET" {
			paths[path] = append(paths[path], "HEAD")
		}
	}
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
					if _, ok := want[id]; !ok {
						t.Errorf("unexpected or duplicate route %s from %s", id, u.ID)
					}
					delete(want, id)
				}
			}
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing route declarations: %v", want)
	}
	for path, methods := range paths {
		slices.Sort(methods)
		methods = slices.Compact(methods)
		req, err := http.NewRequestWithContext(t.Context(), "OPTIONS", server.URL+path, nil)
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
		if resp.StatusCode != 200 || !slices.Equal(actual, methods) {
			t.Errorf("%s: %d Allow %v, want %v", path, resp.StatusCode, actual, methods)
		}
	}
}

func TestExplicitGreetingHEAD(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	site := fixtures.Start(t, "dev", db)
	for _, tc := range []struct {
		method, path, body string
	}{
		{http.MethodGet, "/", "Hello World"},
		{http.MethodHead, "/", ""},
		{http.MethodGet, "/02/koa/hello?something=Beautiful", "Hello Beautiful World"},
		{http.MethodHead, "/02/koa/hello?something=Beautiful", ""},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			status, headers, body, err := testsupport.RequestWithHeaders(t.Context(), site.Client(), site.URL, tc.method, tc.path, "", "")
			if err != nil {
				t.Fatal(err)
			}
			if status != http.StatusOK || headers.Get("Content-Type") != "text/plain; charset=utf-8" || string(body) != tc.body {
				t.Fatalf("got %d %q %q, want 200 text/plain; charset=utf-8 and %q", status, headers.Get("Content-Type"), body, tc.body)
			}
		})
	}
}

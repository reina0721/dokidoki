package compat_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type wireResponse struct {
	Status int         `json:"status"`
	Header http.Header `json:"header"`
	Body   string      `json:"body"`
}

// Each route receives one anonymous request with no query, entity, or cookie.
// Keep its oracle separate from the handlers and from the sorted route registry.
func TestFullHTTPAnonymousWire(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, time.Minute)
	dir := t.TempDir()
	client, url := siteprocess.Start(t, buildCommand(t, dir, "server"), dir, []string{
		"MONGODB_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME=" + db.Name(),
	})
	checkRouteWires(t, "anonymous", slices.Sorted(maps.Keys(frozenRouteOwners())), func(t *testing.T, route string) wireResponse {
		return anonymousResponse(t, client, url, route)
	})
}

func checkRouteWires(t *testing.T, fixture string, routes []string, request func(*testing.T, string) wireResponse) {
	t.Helper()
	data, err := os.ReadFile("testdata/wire/" + fixture + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]wireResponse
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(routes, slices.Sorted(maps.Keys(want))) {
		t.Fatal("wire fixture and frozen product route inventory differ")
	}
	for _, route := range routes {
		t.Run(route, func(t *testing.T) {
			got := request(t, route)
			if !reflect.DeepEqual(got, want[route]) {
				t.Errorf("response mismatch\n got %#v\nwant %#v", got, want[route])
			}
		})
	}
}

func anonymousResponse(t *testing.T, client *http.Client, url, route string) wireResponse {
	t.Helper()
	method, path, _ := strings.Cut(route, " ")
	status, header, raw, err := testsupport.RequestWithHeaders(t.Context(), client, url, method, path, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return stableWire(t, status, header, string(raw))
}

func stableWire(t *testing.T, status int, header http.Header, body string) wireResponse {
	t.Helper()
	date := header.Values("Date")
	if len(date) != 1 {
		t.Fatalf("Date header count %d", len(date))
	}
	if _, err := http.ParseTime(date[0]); err != nil {
		t.Fatalf("invalid Date header %q", date)
	}
	header.Del("Date")
	return wireResponse{Status: status, Header: header, Body: body}
}

// Send incomplete JSON past an authenticated, permitted origin to the content
// routes. The local protocol fixtures make adapter failures deterministic.
func TestContentHTTPMemberWire(t *testing.T) {
	routes, request := contentMemberRequests(t)
	checkRouteWires(t, "content-member", routes, request)
}

func contentMemberRequests(t *testing.T) ([]string, func(*testing.T, string) wireResponse) {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	var routes, permissions []string
	for _, route := range slices.Sorted(maps.Keys(frozenRouteOwners())) {
		_, path, _ := strings.Cut(route, " ")
		switch strings.SplitN(path, "/", 3)[1] {
		case "feed", "video", "favorites", "history", "block":
			routes = append(routes, route)
			permissions = append(permissions, path)
		}
	}
	insertContentRow(t, ctx, db, "user-auths", bson.M{"_id": "wire-member", "UUID": "reader", "uid": int64(7), "token": "fixture-token", "userDataBootstrapHint": "hint", "roles": bson.A{"member"}})
	insertContentRow(t, ctx, db, "rbac-roles", bson.M{"_id": "wire-role", "roleName": "member", "apiPathPermissions": permissions})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(upstream.Close)
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{
		"CORS_ALLOWED_ORIGINS": contentOrigin, "ADMISSION_ALLOWED_ORIGINS": contentOrigin,
		"CF_IMAGES_ENDPOINT_URL": upstream.URL, "CF_IMAGES_TOKEN": "local",
		"CF_STREAM_TUS_ENDPOINT_URL": upstream.URL, "CF_STREAM_TOKEN": "local",
		"ELASTICSEARCH_CLUSTER_HOST": upstream.URL,
	})
	return routes, func(t *testing.T, route string) wireResponse {
		method, path, _ := strings.Cut(route, " ")
		body := ""
		if method != "GET" && method != "HEAD" {
			body = "{"
		}
		got := requestContent(t, server, method, path, body, "uid=7; uuid=reader; token=fixture-token; user-data-bootstrap-hint=hint", contentOrigin, nil)
		return stableWire(t, got.status, got.header, got.body)
	}
}

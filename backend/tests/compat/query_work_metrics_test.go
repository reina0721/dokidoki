package compat_test

import (
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Each of the three query repositories records once. The old dashboard reads
// the completion counter and histogram without a second series for the same call.
func TestQueryPatternLegacyMetricFamiliesOverHTTP(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := socket.Addr().String()
	if err = socket.Close(); err != nil {
		t.Fatal(err)
	}
	srv := fixtures.StartWithConfig(t, "dev", db, map[string]string{"TELEMETRY_METRICS_LISTEN": addr, "TAG_SEARCH_QUERY_TIMEOUT": "5s"})
	const rolePath = "/rbac/getRbacRole"
	if _, err = db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "query-reader", "apiPathPermissions": bson.A{rolePath}}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"_id": "reader", "UUID": "reader", "uid": int64(44), "token": "session", "roles": bson.A{"query-reader"}}); err != nil {
		t.Fatal(err)
	}
	scrape := func() (int, int) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/metrics", nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := srv.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 {
			t.Fatal("metrics unavailable", err)
		}
		var events, observed int
		for line := range strings.SplitSeq(string(raw), "\n") {
			if !strings.Contains(line, `signal="input.work"`) {
				continue
			}
			if (strings.HasPrefix(line, "dokidoki_observations_total{") || strings.HasPrefix(line, "dokidoki_operation_duration_seconds_")) && strings.Contains(line, `operation="query_pattern"`) {
				t.Fatal("published a duplicate series")
			}
			if !strings.Contains(line, `operation="mongo_regex"`) {
				continue
			}
			family, _, _ := strings.Cut(line, "{")
			_, value, ok := strings.Cut(line, "} ")
			if family != "dokidoki_observations_total" && family != "dokidoki_operation_duration_seconds_count" {
				continue
			}
			n, err := strconv.Atoi(value)
			if !ok || err != nil {
				t.Fatal("invalid query count")
			}
			if family == "dokidoki_observations_total" {
				events += n
			} else {
				observed += n
			}
		}
		return events, observed
	}
	if count, observed := scrape(); count != 0 || observed != 0 {
		t.Fatal("unexpected initial query activity")
	}
	for i, path := range []string{"/video/tag/search?tagName=portable", rolePath + "?page=1&roleName=query-reader", "/history/filter?videoTitle=portable"} {
		req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", "uid=44; uuid=reader; token=session")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("query %s: %d, %v", path, res.StatusCode, err)
		}
		if count, observed := scrape(); count != i+1 || observed != i+1 {
			t.Fatalf("query %s: counter %d, histogram %d", path, count, observed)
		}
	}
}

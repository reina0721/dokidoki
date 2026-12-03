package compat_test

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSharedListBudgetRejectsHistoricalRoutesBeforeMaterialization(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	const cookie = "uid=7; token=valid"
	insertContentRow(t, ctx, db, "user-auths", bson.M{"uid": int64(7), "UUID": "reader", "token": "valid"})
	// Enough to flush net/http's small response buffer while WriteList holds the slot.
	bio := strings.Repeat("a", 8192)
	insertContentRow(t, ctx, db, "favorites", bson.M{"_id": coldID(7), "creator": 7, "favoritesId": 1, "favoritesTitle": "test", "favoritesBio": bio})
	addr := detailMetricsAddr(t)
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"WEBPOLICY_LIST_ACTIVE": "1", "WEBPOLICY_LIST_WAITING": "0", "TELEMETRY_METRICS_LISTEN": addr})
	get := func(path, credentials string) string {
		t.Helper()
		w := requestContent(t, site, "GET", path, "", credentials, "", nil)
		if w.status != http.StatusOK || w.header.Get("Content-Type") != contentJSONType || w.header.Get("Cache-Control") != "no-store" {
			t.Fatal(path, w.status, w.header.Get("Content-Type"), w.header.Get("Cache-Control"))
		}
		return w.body
	}
	for path, message := range map[string]string{"/favorites": "获取收藏夹失败，用户校验失败", "/history/filter": "获取用户浏览历史时出错，用户校验失败"} {
		if got := get(path, "uid=7; token=wrong"); got != fmt.Sprintf("{\"success\":false,\"message\":%q}\n", message) {
			t.Fatal(path, got)
		}
	}
	counters := func() map[string]int { return detailCounters(t, site, addr) }
	base := counters()
	want := get("/favorites", cookie)
	if !strings.Contains(want, bio) {
		t.Fatal("missing large folder in authenticated response")
	}
	before := counters()
	required := before["db-read"] - base["db-read"]
	if required < 2 {
		t.Fatal("expected both authenticated account and folders reads", required)
	}
	u, err := url.Parse(site.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := site.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	conn, err := tls.Dial("tcp", u.Host, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// An HTTP/1.1 server drains a small unread request body before flushing its
	// response. Supply its final byte only after both other routes have completed.
	if _, err = fmt.Fprintf(conn, "GET /favorites HTTP/1.1\r\nHost: %s\r\nCookie: %s\r\nContent-Length: 1\r\n\r\n", u.Host, cookie); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(6 * time.Second)
	held := counters()
	for held["db-read"] < before["db-read"]+required {
		if time.Now().After(until) {
			t.Fatalf("blocked request did not complete its query: %v, want %d reads", held, required)
		}
		time.Sleep(5 * time.Millisecond)
		held = counters()
	}
	for path, message := range map[string]string{"/favorites": "获取收藏夹失败，请求收藏夹数据时出错", "/history/filter": "获取用户浏览历史时出错，获取用户浏览历史数据失败"} {
		if got := get(path, cookie); got != fmt.Sprintf("{\"success\":false,\"message\":%q}\n", message) {
			t.Fatalf("%s did not reject at the shared limit: %.150s", path, got)
		}
	}
	if now := counters(); now["db-read"] != held["db-read"] || now["db-write"] != held["db-write"] {
		t.Fatal("rejected lists reached storage", held, now)
	}
	if _, err = conn.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Content-Type") != contentJSONType || string(body) != want {
		t.Fatal("unblocked folder response changed", res.StatusCode, len(body), err)
	}
	if got := get("/history/filter", cookie); got != "{\"success\":true,\"message\":\"用户的浏览历史为空\",\"result\":[]}\n" {
		t.Fatal(got)
	}
}

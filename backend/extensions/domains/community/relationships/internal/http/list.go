package http

import (
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func communityPageSize(q url.Values, cookies Cookies) int64 {
	if !q.Has("pageSize") {
		return 100
	}
	raw := strings.TrimSpace(q.Get("pageSize"))
	if raw == "" {
		return 1
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		if i, ok := cookies.DecimalPrefix(raw); ok {
			return min(100, max(1, i))
		}
		return 100
	}
	return int64(min(100, max(1, n)))
}
func RegisterLists(out transport.Routes, s Actions, cookies Cookies, codec JSON) error {
	if err := addRoute(out, "GET", "/feed/stats", func(w http.ResponseWriter, r *http.Request) {
		uid, _ := cookies.DecimalPrefix(r.URL.Query().Get("targetUid"))
		codec.Write(w, renderTotals(s.Stats(r.Context(), uid)))
	}); err != nil {
		return err
	}
	list := func(fans bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			uid, _ := cookies.DecimalPrefix(q.Get("targetUid"))
			page, _ := cookies.DecimalPrefix(q.Get("page"))
			c := cookies.Read(r)
			codec.Write(w, renderPage(s.List(r.Context(), c.UUID, c.Token, uid, page, communityPageSize(q, cookies), fans)))
		}
	}
	if err := addRoute(out, "GET", "/feed/following/list", list(false)); err != nil {
		return err
	}
	return addRoute(out, "GET", "/feed/follower/list", list(true))
}

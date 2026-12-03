package http

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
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

type Lists interface {
	List(context.Context, string, string, BlockListQuery) list.Page
}

func RegisterList(out transport.Routes, blocks Lists, cookies Cookies, codec JSON) error {
	return addRoute(out, "GET", "/block/list", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		rawPage := q.Get("page")
		if rawPage == "" {
			rawPage = "1"
		}
		page, _ := cookies.DecimalPrefix(rawPage)
		c := cookies.Read(r)
		codec.Write(w, renderList(r.Context(), blocks.List(r.Context(), c.UUID, c.Token, BlockListQuery{Type: rules.BlockKind(q.Get("type")), Page: page, PageSize: communityPageSize(q, cookies)})))
	})
}

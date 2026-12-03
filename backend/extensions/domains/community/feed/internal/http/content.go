package httpapi

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/content"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Cookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
	DecimalPrefix(string) (int64, bool)
}
type JSON interface {
	Write(http.ResponseWriter, any)
}
type Content interface {
	Content(context.Context, string, string, string, int64, int64) content.Page
}

func Handler(s Content, cookie Cookies, codec JSON) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page := int64(1)
		if raw := q.Get("page"); raw != "" {
			var ok bool
			page, ok = cookie.DecimalPrefix(raw)
			if !ok {
				page = -1
			}
		}
		c := cookie.Read(r)
		codec.Write(w, renderContent(s.Content(r.Context(), c.UUID, c.Token, q.Get("feedGroupUuid"), page, communityPageSize(q, cookie))))
	}
}
func communityPageSize(q url.Values, cookie Cookies) int64 {
	if !q.Has("pageSize") {
		return 100
	}
	raw := strings.TrimSpace(q.Get("pageSize"))
	if raw == "" {
		return 1
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		if i, ok := cookie.DecimalPrefix(raw); ok {
			return min(100, max(1, i))
		}
		return 100
	}
	return int64(min(100, max(1, n)))
}

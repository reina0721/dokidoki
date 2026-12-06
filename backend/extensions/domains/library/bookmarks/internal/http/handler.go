package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/locales"
)

const (
	libraryConfigNamespace    = "library"
	defaultBookmarksMaxExport = 2000
	maxBookmarksExportBound   = 10000
)

var reSafePartID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type ListGuard interface {
	RunBounded(http.ResponseWriter, *http.Request, transport.Responder, func())
}

type exportLimitConfig struct {
	BookmarksMaxExport int `json:"bookmarksMaxExport"`
}

type Handlers struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Lists      ListGuard
	Admission  admission.Policy
	Clock      clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me/bookmarks", Handle: h.Guard.RequireSession(h.list)},
		{Method: http.MethodPost, Path: "/api/v1/me/bookmarks", Handle: h.Guard.RequireActiveSession(h.create)},
		{Method: http.MethodPatch, Path: "/api/v1/me/bookmarks/{bookmarkId}", Handle: h.Guard.RequireActiveSession(h.update)},
		{Method: http.MethodDelete, Path: "/api/v1/me/bookmarks/{bookmarkId}", Handle: h.Guard.RequireSession(h.delete)},
		{Method: http.MethodGet, Path: "/api/v1/me/bookmarks/tags", Handle: h.Guard.RequireSession(h.listTags)},
		{Method: http.MethodGet, Path: "/api/v1/me/bookmarks/export", Handle: h.Guard.RequireSession(h.exportMarkdown)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "bookmarks"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func validSafeID(id string) bool {
	return id != "" && utf8.RuneCountInString(id) <= 128 && !strings.ContainsAny(id, "/\\?#\x00\r\n")
}

func normalizeTags(raw []string) ([]string, string) {
	if len(raw) == 0 {
		return []string{}, ""
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		t := strings.TrimSpace(item)
		if t == "" || utf8.RuneCountInString(t) > 32 || strings.ContainsAny(t, "\r\n\x00") {
			return nil, "bookmarks.invalid_input"
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
		if len(out) > api.MaxTagsPerBookmark {
			return nil, "bookmarks.too_many_tags"
		}
	}
	return out, ""
}

func (h Handlers) maxExportLimit(ctx context.Context) int {
	cfg, _, err := runtimecfg.Load(ctx, h.RuntimeCfg, libraryConfigNamespace, exportLimitConfig{
		BookmarksMaxExport: defaultBookmarksMaxExport,
	})
	if err != nil || cfg.BookmarksMaxExport < 1 {
		return defaultBookmarksMaxExport
	}
	if cfg.BookmarksMaxExport > maxBookmarksExportBound {
		return maxBookmarksExportBound
	}
	return cfg.BookmarksMaxExport
}

func (h Handlers) list(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		q := r.URL.Query()
		pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_pagination", errs...)
			return
		}
		targetType := strings.TrimSpace(q.Get("targetType"))
		if targetType != "" && !api.ValidTargetType(targetType) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_target")
			return
		}
		targetID := strings.TrimSpace(q.Get("targetId"))
		if targetID != "" && !validSafeID(targetID) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_target")
			return
		}
		tag := strings.TrimSpace(q.Get("tag"))
		if utf8.RuneCountInString(tag) > 32 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
			return
		}
		search := strings.TrimSpace(q.Get("q"))
		if utf8.RuneCountInString(search) > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
			return
		}
		rows, total, err := h.Store.List(r.Context(), api.ListQuery{
			AccountID:  p.AccountID,
			TargetType: targetType,
			TargetID:   targetID,
			Tag:        tag,
			Query:      search,
			Page:       pg.Page,
			PageSize:   pg.PageSize,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "bookmarks.service_unavailable")
			return
		}
		out := make([]BookmarkData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toBookmarkData(row))
		}
		h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
			Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
		}})
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}

func (h Handlers) create(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateBookmarkRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	targetType := strings.TrimSpace(in.TargetType)
	targetID := strings.TrimSpace(in.TargetID)
	if !api.ValidTargetType(targetType) || !validSafeID(targetID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_target")
		return
	}
	workTitle := strings.TrimSpace(in.WorkTitle)
	partID := strings.TrimSpace(in.PartID)
	paragraphHash := strings.TrimSpace(in.ParagraphHash)
	quoteText := strings.TrimSpace(in.QuoteText)
	note := strings.TrimSpace(in.Note)
	color := strings.TrimSpace(in.Color)

	if utf8.RuneCountInString(workTitle) > 200 ||
		utf8.RuneCountInString(paragraphHash) > 128 ||
		utf8.RuneCountInString(quoteText) > 2000 ||
		utf8.RuneCountInString(note) > 2000 ||
		!api.ValidColor(color) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
		return
	}
	if partID != "" && !reSafePartID.MatchString(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
		return
	}
	if in.TimeSeconds != nil {
		v := *in.TimeSeconds
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
			return
		}
	}
	if in.StartOffset != nil && *in.StartOffset < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
		return
	}
	if in.EndOffset != nil && *in.EndOffset < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
		return
	}
	if in.StartOffset != nil && in.EndOffset != nil && *in.EndOffset < *in.StartOffset {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
		return
	}
	if in.TimeSeconds == nil && paragraphHash == "" && quoteText == "" && note == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
		return
	}
	tags, tagErr := normalizeTags(in.Tags)
	if tagErr != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, tagErr)
		return
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "bookmarks.rate_limited", nil)
		return
	}
	defer release()

	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		AccountID:     p.AccountID,
		UID:           p.UID,
		TargetType:    targetType,
		TargetID:      targetID,
		WorkTitle:     workTitle,
		TimeSeconds:   in.TimeSeconds,
		PartID:        partID,
		ParagraphHash: paragraphHash,
		QuoteText:     quoteText,
		StartOffset:   in.StartOffset,
		EndOffset:     in.EndOffset,
		Note:          note,
		Tags:          tags,
		Color:         color,
		Now:           clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "bookmarks.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toBookmarkData(saved))
}

func (h Handlers) update(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	bookmarkID := strings.TrimSpace(r.PathValue("bookmarkId"))
	if !validSafeID(bookmarkID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_id")
		return
	}
	var in UpdateBookmarkRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch := api.UpdateInput{
		BookmarkID: bookmarkID,
		AccountID:  p.AccountID,
		Now:        clock.Now(h.Clock).UnixMilli(),
	}
	if in.WorkTitle.Set {
		v := ""
		if !in.WorkTitle.Null {
			v = strings.TrimSpace(in.WorkTitle.Value)
			if utf8.RuneCountInString(v) > 200 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
		}
		patch.WorkTitle = &v
	}
	if in.TimeSeconds.Set {
		patch.TimeSecondsSet = true
		if !in.TimeSeconds.Null {
			v := in.TimeSeconds.Value
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
			patch.TimeSeconds = &v
		}
	}
	if in.PartID.Set {
		v := ""
		if !in.PartID.Null {
			v = strings.TrimSpace(in.PartID.Value)
			if v != "" && !reSafePartID.MatchString(v) {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
		}
		patch.PartID = &v
	}
	if in.ParagraphHash.Set {
		v := ""
		if !in.ParagraphHash.Null {
			v = strings.TrimSpace(in.ParagraphHash.Value)
			if utf8.RuneCountInString(v) > 128 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
		}
		patch.ParagraphHash = &v
	}
	if in.QuoteText.Set {
		v := ""
		if !in.QuoteText.Null {
			v = strings.TrimSpace(in.QuoteText.Value)
			if utf8.RuneCountInString(v) > 2000 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
		}
		patch.QuoteText = &v
	}
	if in.StartOffset.Set {
		patch.StartOffsetSet = true
		if !in.StartOffset.Null {
			if in.StartOffset.Value < 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
			v := in.StartOffset.Value
			patch.StartOffset = &v
		}
	}
	if in.EndOffset.Set {
		patch.EndOffsetSet = true
		if !in.EndOffset.Null {
			if in.EndOffset.Value < 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
			v := in.EndOffset.Value
			patch.EndOffset = &v
		}
	}
	if patch.StartOffset != nil && patch.EndOffset != nil && *patch.EndOffset < *patch.StartOffset {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
		return
	}
	if in.Note.Set {
		v := ""
		if !in.Note.Null {
			v = strings.TrimSpace(in.Note.Value)
			if utf8.RuneCountInString(v) > 2000 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
		}
		patch.Note = &v
	}
	if in.Tags.Set {
		patch.TagsSet = true
		if in.Tags.Null {
			patch.Tags = []string{}
		} else {
			tags, tagErr := normalizeTags(in.Tags.Value)
			if tagErr != "" {
				h.writeErr(w, r, http.StatusUnprocessableEntity, tagErr)
				return
			}
			patch.Tags = tags
		}
	}
	if in.Color.Set {
		v := ""
		if !in.Color.Null {
			v = strings.TrimSpace(in.Color.Value)
			if !api.ValidColor(v) {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
				return
			}
		}
		patch.Color = &v
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "bookmarks.rate_limited", nil)
		return
	}
	defer release()

	saved, err := h.Store.Update(r.Context(), patch)
	switch {
	case err == nil:
		h.Responder.OK(w, r, toBookmarkData(saved))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "bookmarks.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "bookmarks.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "bookmarks.service_unavailable")
	}
}

func (h Handlers) delete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	bookmarkID := strings.TrimSpace(r.PathValue("bookmarkId"))
	if !validSafeID(bookmarkID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "bookmarks.rate_limited", nil)
		return
	}
	defer release()

	err := h.Store.Delete(r.Context(), p.AccountID, bookmarkID)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "bookmarks.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "bookmarks.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "bookmarks.service_unavailable")
	}
}

func (h Handlers) listTags(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	rows, err := h.Store.ListTags(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "bookmarks.service_unavailable")
		return
	}
	out := make([]TagCountData, 0, len(rows))
	for _, row := range rows {
		out = append(out, TagCountData{Tag: row.Tag, Count: row.Count})
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) exportMarkdown(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		q := r.URL.Query()
		targetType := strings.TrimSpace(q.Get("targetType"))
		if targetType != "" && !api.ValidTargetType(targetType) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_target")
			return
		}
		tag := strings.TrimSpace(q.Get("tag"))
		if utf8.RuneCountInString(tag) > 32 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "bookmarks.invalid_input")
			return
		}
		limit := h.maxExportLimit(r.Context())
		items, err := h.Store.ListForExport(r.Context(), api.ExportQuery{
			AccountID:  p.AccountID,
			Tag:        tag,
			TargetType: targetType,
			Limit:      limit,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "bookmarks.service_unavailable")
			return
		}
		md := RenderExportMarkdown(items, tag, targetType)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="bookmarks-export.md"`)
		w.WriteHeader(http.StatusOK)
		// HTTP status and headers are already committed; client disconnect errors cannot be recovered.
		_, _ = w.Write([]byte(md))
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}

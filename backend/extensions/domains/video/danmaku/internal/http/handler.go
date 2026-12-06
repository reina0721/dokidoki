package httpapi

import (
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/locales"
)

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type EmitDanmakuRequest struct {
	TimeSeconds   float64 `json:"timeSeconds"`
	Text          string  `json:"text"`
	Color         string  `json:"color"`
	Mode          string  `json:"mode"`
	FontSize      string  `json:"fontSize"`
	EnableRainbow bool    `json:"enableRainbow"`
}

type DanmakuData struct {
	DanmakuID     string  `json:"danmakuId"`
	TimeSeconds   float64 `json:"timeSeconds"`
	Text          string  `json:"text"`
	Color         string  `json:"color"`
	Mode          string  `json:"mode"`
	FontSize      string  `json:"fontSize"`
	EnableRainbow bool    `json:"enableRainbow,omitempty"`
	CreatedAt     string  `json:"createdAt,omitempty"`
}

type Handlers struct {
	Store     api.Store
	Guard     Guard
	Responder transport.Responder
	Admission admission.Policy
	Audit     audit.Recorder
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/danmaku", Handle: h.Guard.Optional(h.list)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/danmaku", Handle: h.Guard.RequireActiveSession(h.emit)},
		{Method: http.MethodDelete, Path: "/api/v1/danmaku/{danmakuId}", Handle: h.Guard.RequireSession(h.deleteOwned)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/danmaku/{danmakuId}", Permission: "admin.danmaku.moderate", Handle: h.Guard.RequirePermission("admin.danmaku.moderate", h.adminDelete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "danmaku"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil)
}

func toData(it api.Item) DanmakuData {
	ts := ""
	if it.CreatedAt > 0 {
		ts = time.UnixMilli(it.CreatedAt).UTC().Format(time.RFC3339)
	}
	return DanmakuData{
		DanmakuID:     it.DanmakuID,
		TimeSeconds:   it.TimeSeconds,
		Text:          it.Text,
		Color:         it.Color,
		Mode:          it.Mode,
		FontSize:      it.FontSize,
		EnableRainbow: it.EnableRainbow,
		CreatedAt:     ts,
	}
}

func (h Handlers) list(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	q := api.RangeQuery{VideoRef: ref, Limit: 500}
	if viewer != nil {
		q.ViewerAccountID = viewer.AccountID
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("fromSeconds")); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		q.FromSeconds = &v
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("toSeconds")); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		q.ToSeconds = &v
	}
	if q.FromSeconds != nil && q.ToSeconds != nil && *q.FromSeconds > *q.ToSeconds {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
		return
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 2000 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		q.Limit = n
	}
	rows, err := h.Store.List(r.Context(), q)
	if errors.Is(err, api.ErrVideoNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	out := make([]DanmakuData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toData(row))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) emit(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	var in EmitDanmakuRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > 200 || math.IsNaN(in.TimeSeconds) || math.IsInf(in.TimeSeconds, 0) || in.TimeSeconds < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	color := strings.TrimSpace(in.Color)
	if color == "" {
		color = "#FFFFFF"
	}
	if !hexColorRe.MatchString(color) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	mode := strings.TrimSpace(in.Mode)
	if mode == "" {
		mode = api.ModeScroll
	}
	if mode != api.ModeScroll && mode != api.ModeTop && mode != api.ModeBottom {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	fontSize := strings.TrimSpace(in.FontSize)
	if fontSize == "" {
		fontSize = api.FontMedium
	}
	if fontSize != api.FontSmall && fontSize != api.FontMedium && fontSize != api.FontLarge {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "danmaku.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Emit(r.Context(), api.EmitInput{
		VideoRef:      ref,
		AccountID:     p.AccountID,
		UID:           p.UID,
		TimeSeconds:   in.TimeSeconds,
		Text:          text,
		Color:         strings.ToUpper(color),
		Mode:          mode,
		FontSize:      fontSize,
		EnableRainbow: in.EnableRainbow,
		Now:           clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.Created(w, r, toData(saved))
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "danmaku.blocked")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

func (h Handlers) deleteOwned(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("danmakuId"))
	if id == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "danmaku.rate_limited", nil)
		return
	}
	defer release()
	err := h.Store.Delete(r.Context(), id, p.AccountID, false, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "danmaku.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "danmaku.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("danmakuId"))
	if id == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	err := h.Store.Delete(r.Context(), id, p.AccountID, true, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("danmaku.admin.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("danmaku", id), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "danmaku.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

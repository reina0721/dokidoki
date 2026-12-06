package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/locales"
)

const (
	libraryConfigNamespace   = "library"
	defaultAutoRemovePercent = 90.0
	maxWatchLaterReorderSize = 500
)

var reSafePartID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type ListGuard interface {
	RunBounded(http.ResponseWriter, *http.Request, transport.Responder, func())
}

// UserPreferences matches profiles.preferences@1 via unnamed struct alias (zero cross-leaf Go import).
type UserPreferences = struct {
	Locale        string
	Timezone      string
	UnitSystem    string
	ReducedMotion bool
	NoViewHistory bool
}

type PreferencesReader interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

// ResolvedVideo matches videos.resolver@1 via unnamed struct alias (zero cross-leaf Go import).
type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type libraryAutoRemoveConfig struct {
	AutoRemovePercent        float64 `json:"autoRemovePercent"`
	AutoRemoveFromWatchLater bool    `json:"autoRemoveFromWatchLater"`
}

type Handlers struct {
	Writer      api.Writer
	Reader      api.Reader
	Progress    api.ProgressStore
	WatchLater  api.WatchLaterStore
	Consumption api.ConsumptionStore
	RuntimeCfg  runtimecfg.Reader
	Preferences PreferencesReader
	Videos      VideoResolver
	Guard       Guard
	Responder   transport.Responder
	Lists       ListGuard
	Admission   admission.Policy
	Clock       clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPut, Path: "/api/v1/me/history/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.upsert)},
		{Method: http.MethodDelete, Path: "/api/v1/me/history/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.deleteEntry)},
		{Method: http.MethodDelete, Path: "/api/v1/me/history", Handle: h.Guard.RequireSession(h.clearAll)},
		{Method: http.MethodGet, Path: "/api/v1/me/history", Handle: h.Guard.RequireSession(h.list)},
		{Method: http.MethodPut, Path: "/api/v1/me/playback-progress/{videoRef}", Handle: h.Guard.RequireSession(h.syncPlaybackProgress)},
		{Method: http.MethodGet, Path: "/api/v1/me/playback-progress/{videoRef}", Handle: h.Guard.RequireSession(h.getPlaybackProgress)},
		{Method: http.MethodGet, Path: "/api/v1/me/playback-progress", Handle: h.Guard.RequireSession(h.listPlaybackProgress)},

		// Watch & Read Later bounded queue
		{Method: http.MethodGet, Path: "/api/v1/me/watch-later", Handle: h.Guard.RequireSession(h.listWatchLater)},
		{Method: http.MethodPut, Path: "/api/v1/me/watch-later/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.enqueueWatchLater)},
		{Method: http.MethodDelete, Path: "/api/v1/me/watch-later/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.removeWatchLater)},
		{Method: http.MethodDelete, Path: "/api/v1/me/watch-later", Handle: h.Guard.RequireSession(h.clearWatchLater)},
		{Method: http.MethodPatch, Path: "/api/v1/me/watch-later/reorder", Handle: h.Guard.RequireSession(h.reorderWatchLater)},

		// Unified cross-genre consumption progress
		{Method: http.MethodPut, Path: "/api/v1/me/consumption-progress/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.syncConsumptionProgress)},
		{Method: http.MethodGet, Path: "/api/v1/me/consumption-progress/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.getConsumptionProgress)},
		{Method: http.MethodGet, Path: "/api/v1/me/consumption-progress", Handle: h.Guard.RequireSession(h.listConsumptionProgress)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "history"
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

func validTargetType(t string) bool {
	return t == api.TargetVideo || t == api.TargetPhoto
}

func validSafeTargetID(id string) bool {
	return id != "" && utf8.RuneCountInString(id) <= 128 && !strings.ContainsAny(id, "/\\?#\x00\r\n")
}

func (h Handlers) autoRemoveSettings(ctx context.Context) (enabled bool, threshold float64) {
	cfg, _, err := runtimecfg.Load(ctx, h.RuntimeCfg, libraryConfigNamespace, libraryAutoRemoveConfig{
		AutoRemovePercent:        defaultAutoRemovePercent,
		AutoRemoveFromWatchLater: true,
	})
	if err != nil {
		return true, defaultAutoRemovePercent
	}
	pct := cfg.AutoRemovePercent
	if math.IsNaN(pct) || math.IsInf(pct, 0) || pct <= 0 || pct > 100 {
		pct = defaultAutoRemovePercent
	}
	return cfg.AutoRemoveFromWatchLater, pct
}

func (h Handlers) maybeAutoRemoveWatchLater(ctx context.Context, accountID, targetType string, candidateIDs []string, completed bool, readPercent, positionSeconds, durationSeconds float64) bool {
	if h.WatchLater == nil || len(candidateIDs) == 0 {
		return false
	}
	enabled, threshold := h.autoRemoveSettings(ctx)
	if !enabled {
		return false
	}
	reached := completed || readPercent >= threshold
	if !reached && durationSeconds > 0 {
		if (positionSeconds/durationSeconds)*100.0 >= threshold {
			reached = true
		}
	}
	if !reached {
		return false
	}
	seen := make(map[string]bool, len(candidateIDs))
	removedAny := false
	for _, id := range candidateIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if removed, err := h.WatchLater.Remove(ctx, accountID, targetType, id); err == nil && removed {
			removedAny = true
		}
	}
	return removedAny
}

func (h Handlers) upsert(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !validTargetType(targetType) || targetID == "" || utf8.RuneCountInString(targetID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	var in UpsertHistoryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	req := api.UpsertInput{
		AccountID:  p.AccountID,
		UID:        p.UID,
		TargetType: targetType,
		TargetID:   targetID,
		Now:        clock.Now(h.Clock).UnixMilli(),
	}
	if in.Anchor.Set {
		v := ""
		if !in.Anchor.Null {
			v = strings.TrimSpace(in.Anchor.Value)
			if utf8.RuneCountInString(v) > 128 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
				return
			}
		}
		req.Anchor = &v
	}
	if in.Title.Set {
		v := ""
		if !in.Title.Null {
			v = strings.TrimSpace(in.Title.Value)
			if utf8.RuneCountInString(v) > 200 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
				return
			}
		}
		req.Title = &v
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Writer.Upsert(r.Context(), req)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toEntryData(saved))
}

func (h Handlers) deleteEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !validTargetType(targetType) || targetID == "" || utf8.RuneCountInString(targetID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if err := h.Writer.DeleteEntry(r.Context(), p.AccountID, targetType, targetID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) clearAll(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if err := h.Writer.ClearAll(r.Context(), p.AccountID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) list(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_pagination", errs...)
			return
		}
		targetType := strings.TrimSpace(r.URL.Query().Get("targetType"))
		if targetType != "" && !validTargetType(targetType) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("query"))
		if utf8.RuneCountInString(query) > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
			return
		}
		rows, total, err := h.Reader.List(r.Context(), api.ListQuery{
			AccountID:  p.AccountID,
			TargetType: targetType,
			Query:      query,
			Page:       pg.Page,
			PageSize:   pg.PageSize,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		out := make([]HistoryEntryData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toEntryData(row))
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

func (h Handlers) resolveVideoRef(w http.ResponseWriter, r *http.Request, ref string) (videoUUID string, videoID int64, ok bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || utf8.RuneCountInString(ref) > 128 || strings.ContainsAny(ref, "/\\?#\x00\r\n") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return "", 0, false
	}
	if h.Videos != nil {
		rv, found, err := h.Videos.Resolve(r.Context(), ref)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return "", 0, false
		}
		if !found || rv.VideoUUID == "" {
			h.writeErr(w, r, http.StatusNotFound, "history.video_not_found")
			return "", 0, false
		}
		return rv.VideoUUID, rv.VideoID, true
	}
	return ref, 0, true
}

func (h Handlers) syncPlaybackProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	rawRef := strings.TrimSpace(r.PathValue("videoRef"))
	videoUUID, videoID, ok := h.resolveVideoRef(w, r, rawRef)
	if !ok {
		return
	}
	var in SyncPlaybackProgressRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	partID := strings.TrimSpace(in.PartID)
	if !reSafePartID.MatchString(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	if math.IsNaN(in.PositionSeconds) || math.IsInf(in.PositionSeconds, 0) || in.PositionSeconds < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	if math.IsNaN(in.DurationSeconds) || math.IsInf(in.DurationSeconds, 0) || in.DurationSeconds < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	if in.ClientUpdatedAt < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	deviceID := strings.TrimSpace(in.DeviceID)
	if utf8.RuneCountInString(deviceID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}

	pos := in.PositionSeconds
	if in.DurationSeconds > 0 && pos > in.DurationSeconds {
		pos = in.DurationSeconds
	}
	nowMillis := clock.Now(h.Clock).UnixMilli()
	clientTS := in.ClientUpdatedAt
	if clientTS == 0 {
		clientTS = nowMillis
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()

	// Honor user preference NoViewHistory by acknowledging cleanly without persisting.
	if h.Preferences != nil {
		if prefs, found, pErr := h.Preferences.PreferencesByAccountID(r.Context(), p.AccountID); pErr == nil && found && prefs.NoViewHistory {
			h.Responder.OK(w, r, SyncPlaybackProgressData{
				VideoUUID: videoUUID,
				VideoID:   videoID,
				Part: toPartProgressData(api.PartProgress{
					PartID:          partID,
					PositionSeconds: pos,
					DurationSeconds: in.DurationSeconds,
					Completed:       in.Completed,
					DeviceID:        deviceID,
					ClientUpdatedAt: clientTS,
					UpdatedAt:       nowMillis,
				}),
				Accepted:  false,
				Persisted: false,
			})
			return
		}
	}

	if h.Progress == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}

	partState, accepted, err := h.Progress.SyncProgress(r.Context(), api.ProgressSyncInput{
		AccountID:       p.AccountID,
		UID:             p.UID,
		VideoUUID:       videoUUID,
		VideoID:         videoID,
		PartID:          partID,
		PositionSeconds: pos,
		DurationSeconds: in.DurationSeconds,
		Completed:       in.Completed,
		DeviceID:        deviceID,
		ClientUpdatedAt: clientTS,
		UpdatedAt:       nowMillis,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}

	candidates := []string{videoUUID, rawRef}
	if videoID > 0 {
		candidates = append(candidates, strconv.FormatInt(videoID, 10))
	}
	wlRemoved := false
	if accepted {
		wlRemoved = h.maybeAutoRemoveWatchLater(r.Context(), p.AccountID, api.TargetVideo, candidates, in.Completed, 0, pos, in.DurationSeconds)
	}

	h.Responder.OK(w, r, SyncPlaybackProgressData{
		VideoUUID:         videoUUID,
		VideoID:           videoID,
		Part:              toPartProgressData(partState),
		Accepted:          accepted,
		Persisted:         true,
		WatchLaterRemoved: wlRemoved,
	})
}

func (h Handlers) getPlaybackProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID, _, ok := h.resolveVideoRef(w, r, r.PathValue("videoRef"))
	if !ok {
		return
	}
	if h.Progress == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	doc, found, err := h.Progress.GetProgress(r.Context(), p.AccountID, videoUUID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "history.progress_not_found")
		return
	}
	h.Responder.OK(w, r, toPlaybackProgressData(doc))
}

func (h Handlers) listPlaybackProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_pagination", errs...)
			return
		}
		if h.Progress == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		rows, total, err := h.Progress.ListProgress(r.Context(), p.AccountID, pg.Page, pg.PageSize)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		out := make([]PlaybackProgressData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toPlaybackProgressData(row))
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

func (h Handlers) listWatchLater(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(
			r.URL.Query(),
			20,
			100,
			[]string{api.WatchLaterSortPosition, api.WatchLaterSortAddedAt},
			api.WatchLaterSortPosition,
			"",
		)
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_pagination", errs...)
			return
		}
		targetType := strings.TrimSpace(r.URL.Query().Get("targetType"))
		if targetType != "" && !api.ValidWatchLaterTargetType(targetType) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
			return
		}
		if h.WatchLater == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		rows, total, err := h.WatchLater.List(r.Context(), api.WatchLaterListQuery{
			AccountID:  p.AccountID,
			TargetType: targetType,
			Sort:       pg.SortBy,
			Page:       pg.Page,
			PageSize:   pg.PageSize,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		out := make([]WatchLaterItemData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toWatchLaterItemData(row))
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

func (h Handlers) enqueueWatchLater(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !api.ValidWatchLaterTargetType(targetType) || !validSafeTargetID(targetID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	input := api.WatchLaterEnqueueInput{
		AccountID:  p.AccountID,
		UID:        p.UID,
		TargetType: targetType,
		TargetID:   targetID,
		Now:        clock.Now(h.Clock).UnixMilli(),
	}
	if r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 {
		var in EnqueueWatchLaterRequest
		if !h.Responder.Decode(w, r, &in) {
			return
		}
		if in.Title.Set {
			v := ""
			if !in.Title.Null {
				v = strings.TrimSpace(in.Title.Value)
				if utf8.RuneCountInString(v) > 200 {
					h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
					return
				}
			}
			input.Title = &v
		}
		if in.Cover.Set {
			v := ""
			if !in.Cover.Null {
				v = strings.TrimSpace(in.Cover.Value)
				if utf8.RuneCountInString(v) > 256 {
					h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
					return
				}
			}
			input.Cover = &v
		}
		if in.Note.Set {
			v := ""
			if !in.Note.Null {
				v = strings.TrimSpace(in.Note.Value)
				if utf8.RuneCountInString(v) > 500 {
					h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
					return
				}
			}
			input.Note = &v
		}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if h.WatchLater == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	saved, _, err := h.WatchLater.Enqueue(r.Context(), input)
	switch {
	case err == nil:
		h.Responder.OK(w, r, toWatchLaterItemData(saved))
	case errors.Is(err, api.ErrWatchLaterFull):
		h.writeErr(w, r, http.StatusConflict, "history.watch_later_full")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
	}
}

func (h Handlers) removeWatchLater(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !api.ValidWatchLaterTargetType(targetType) || !validSafeTargetID(targetID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if h.WatchLater == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	if _, err := h.WatchLater.Remove(r.Context(), p.AccountID, targetType, targetID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) clearWatchLater(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if h.WatchLater == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	if err := h.WatchLater.Clear(r.Context(), p.AccountID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) reorderWatchLater(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in ReorderWatchLaterRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Items) == 0 || len(in.Items) > maxWatchLaterReorderSize {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	items := make([]api.WatchLaterReorderItem, 0, len(in.Items))
	for idx, it := range in.Items {
		tt := strings.TrimSpace(it.TargetType)
		tid := strings.TrimSpace(it.TargetID)
		if !api.ValidWatchLaterTargetType(tt) || !validSafeTargetID(tid) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
			return
		}
		pos := int64(idx + 1)
		if it.Position != nil {
			if *it.Position < 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
				return
			}
			pos = *it.Position
		}
		items = append(items, api.WatchLaterReorderItem{
			TargetType: tt,
			TargetID:   tid,
			Position:   pos,
		})
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if h.WatchLater == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	updated, err := h.WatchLater.Reorder(r.Context(), p.AccountID, items, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.OK(w, r, ReorderWatchLaterData{UpdatedCount: updated})
}

func (h Handlers) syncConsumptionProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !api.ValidConsumptionTargetType(targetType) || !validSafeTargetID(targetID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	var in SyncConsumptionProgressRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if math.IsNaN(in.ReadPercent) || math.IsInf(in.ReadPercent, 0) || in.ReadPercent < 0 || in.ReadPercent > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	if math.IsNaN(in.PositionSeconds) || math.IsInf(in.PositionSeconds, 0) || in.PositionSeconds < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	if math.IsNaN(in.DurationSeconds) || math.IsInf(in.DurationSeconds, 0) || in.DurationSeconds < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	if math.IsNaN(in.WatchedDurationSeconds) || math.IsInf(in.WatchedDurationSeconds, 0) || in.WatchedDurationSeconds < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	if in.ClientUpdatedAt < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}
	paragraphHash := strings.TrimSpace(in.ParagraphHash)
	title := strings.TrimSpace(in.Title)
	deviceID := strings.TrimSpace(in.DeviceID)
	if utf8.RuneCountInString(paragraphHash) > 128 || utf8.RuneCountInString(title) > 200 || utf8.RuneCountInString(deviceID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
		return
	}

	pos := in.PositionSeconds
	if in.DurationSeconds > 0 && pos > in.DurationSeconds {
		pos = in.DurationSeconds
	}
	nowMillis := clock.Now(h.Clock).UnixMilli()
	clientTS := in.ClientUpdatedAt
	if clientTS == 0 {
		clientTS = nowMillis
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()

	// Respect NoViewHistory preference by acknowledging cleanly without persisting.
	if h.Preferences != nil {
		if prefs, found, pErr := h.Preferences.PreferencesByAccountID(r.Context(), p.AccountID); pErr == nil && found && prefs.NoViewHistory {
			h.Responder.OK(w, r, SyncConsumptionProgressData{
				Progress: toConsumptionProgressData(api.ConsumptionProgress{
					AccountID:              p.AccountID,
					UID:                    p.UID,
					TargetType:             targetType,
					TargetID:               targetID,
					ReadPercent:            in.ReadPercent,
					ParagraphHash:          paragraphHash,
					PositionSeconds:        pos,
					DurationSeconds:        in.DurationSeconds,
					WatchedDurationSeconds: in.WatchedDurationSeconds,
					Completed:              in.Completed,
					Title:                  title,
					DeviceID:               deviceID,
					ClientUpdatedAt:        clientTS,
					UpdatedAt:              nowMillis,
				}),
				Accepted:  false,
				Persisted: false,
			})
			return
		}
	}

	if h.Consumption == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}

	saved, accepted, err := h.Consumption.Sync(r.Context(), api.ConsumptionSyncInput{
		AccountID:              p.AccountID,
		UID:                    p.UID,
		TargetType:             targetType,
		TargetID:               targetID,
		ReadPercent:            in.ReadPercent,
		ParagraphHash:          paragraphHash,
		PositionSeconds:        pos,
		DurationSeconds:        in.DurationSeconds,
		WatchedDurationSeconds: in.WatchedDurationSeconds,
		Completed:              in.Completed,
		Title:                  title,
		DeviceID:               deviceID,
		ClientUpdatedAt:        clientTS,
		UpdatedAt:              nowMillis,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}

	wlRemoved := false
	if accepted {
		wlRemoved = h.maybeAutoRemoveWatchLater(r.Context(), p.AccountID, targetType, []string{targetID}, in.Completed, in.ReadPercent, pos, in.DurationSeconds)
	}

	h.Responder.OK(w, r, SyncConsumptionProgressData{
		Progress:          toConsumptionProgressData(saved),
		Accepted:          accepted,
		Persisted:         true,
		WatchLaterRemoved: wlRemoved,
	})
}

func (h Handlers) getConsumptionProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !api.ValidConsumptionTargetType(targetType) || !validSafeTargetID(targetID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	if h.Consumption == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	doc, found, err := h.Consumption.Get(r.Context(), p.AccountID, targetType, targetID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "history.consumption_not_found")
		return
	}
	h.Responder.OK(w, r, toConsumptionProgressData(doc))
}

func (h Handlers) listConsumptionProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_pagination", errs...)
			return
		}
		targetType := strings.TrimSpace(r.URL.Query().Get("targetType"))
		if targetType != "" && !api.ValidConsumptionTargetType(targetType) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
			return
		}
		if h.Consumption == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		rows, total, err := h.Consumption.List(r.Context(), api.ConsumptionListQuery{
			AccountID:  p.AccountID,
			TargetType: targetType,
			Page:       pg.Page,
			PageSize:   pg.PageSize,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		out := make([]ConsumptionProgressData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toConsumptionProgressData(row))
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

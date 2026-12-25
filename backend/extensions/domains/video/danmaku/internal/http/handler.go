package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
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
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/masksvg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/policy"
)

const (
	maxPartID = 10000

	permAdminModerate  = "admin.danmaku.moderate"
	permAdvancedScript = "danmaku.advanced_script.emit"
	permSubtitlePool   = "danmaku.subtitle_pool.emit"

	realtimeChannelPrefix = "video:"
	realtimeEventDomain   = "danmaku"
	realtimeEventNew      = realtimeEventDomain + ".new"
)

var (
	hexColorRe   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	fontFamilyRe = regexp.MustCompile(`^[a-zA-Z0-9 _,\-]{1,64}$`)
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type PermissionChecker interface {
	AllowedPermission(context.Context, access.Principal, string) (bool, error)
}

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
}

type ScriptData struct {
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	EndX        float64 `json:"endX"`
	EndY        float64 `json:"endY"`
	DurationMs  int     `json:"durationMs"`
	Opacity     float64 `json:"opacity"`
	FontFamily  string  `json:"fontFamily,omitempty"`
	ZIndex      int     `json:"zIndex"`
	Anchor      string  `json:"anchor,omitempty"`
	RotationDeg float64 `json:"rotationDeg"`
}

type EmitDanmakuRequest struct {
	PartID        int         `json:"partId,omitempty"`
	TimeSeconds   float64     `json:"timeSeconds"`
	Text          string      `json:"text"`
	Color         string      `json:"color"`
	Mode          string      `json:"mode"`
	FontSize      string      `json:"fontSize"`
	EnableRainbow bool        `json:"enableRainbow"`
	Pool          string      `json:"pool,omitempty"`
	Script        *ScriptData `json:"script,omitempty"`
}

type DanmakuData struct {
	DanmakuID     string      `json:"danmakuId"`
	VideoUUID     string      `json:"videoUuid,omitempty"`
	PartID        int         `json:"partId"`
	TimeSeconds   float64     `json:"timeSeconds"`
	Text          string      `json:"text"`
	Color         string      `json:"color"`
	Mode          string      `json:"mode"`
	FontSize      string      `json:"fontSize"`
	EnableRainbow bool        `json:"enableRainbow,omitempty"`
	Pool          string      `json:"pool"`
	Script        *ScriptData `json:"script,omitempty"`
	UpvoteCount   int64       `json:"upvoteCount"`
	ViewerUpvoted bool        `json:"viewerUpvoted,omitempty"`
	HighWeight    bool        `json:"highWeight,omitempty"`
	DayKey        string      `json:"dayKey,omitempty"`
	CreatedAt     string      `json:"createdAt,omitempty"`
}

type MigratePartsRequest struct {
	Limit int `json:"limit"`
}

type MigratePartsData struct {
	MatchedCount   int64 `json:"matchedCount"`
	ModifiedCount  int64 `json:"modifiedCount"`
	RemainingCount int64 `json:"remainingCount"`
}

type UpvoteData struct {
	DanmakuID     string `json:"danmakuId"`
	UpvoteCount   int64  `json:"upvoteCount"`
	ViewerUpvoted bool   `json:"viewerUpvoted"`
	HighWeight    bool   `json:"highWeight"`
}

type MaskKeyframeData struct {
	TimeMs int64  `json:"timeMs"`
	SVG    string `json:"svg"`
}

type MaskSegmentData struct {
	SegmentIndex int                `json:"segmentIndex"`
	Format       string             `json:"format,omitempty"`
	StartMs      int64              `json:"startMs"`
	EndMs        int64              `json:"endMs"`
	Version      int64              `json:"version,omitempty"`
	Keyframes    []MaskKeyframeData `json:"keyframes"`
}

type UpsertMasksRequest struct {
	Format     string            `json:"format,omitempty"`
	ReplaceAll bool              `json:"replaceAll,omitempty"`
	Segments   []MaskSegmentData `json:"segments"`
}

type UpsertMasksData struct {
	VideoUUID    string `json:"videoUuid"`
	PartID       int    `json:"partId"`
	Version      int64  `json:"version"`
	ETag         string `json:"etag"`
	SegmentCount int    `json:"segmentCount"`
}

type MaskListData struct {
	VideoUUID string            `json:"videoUuid"`
	PartID    int               `json:"partId"`
	Version   int64             `json:"version"`
	ETag      string            `json:"etag"`
	Segments  []MaskSegmentData `json:"segments"`
}

type GenerateMaskRequest struct {
	DurationMs  int64  `json:"durationMs,omitempty"`
	Mode        string `json:"mode,omitempty"`
	UseBaseline bool   `json:"useBaseline,omitempty"`
}

type GenerateMaskData struct {
	JobID     string `json:"jobId"`
	Status    string `json:"status"`
	VideoUUID string `json:"videoUuid"`
	PartID    int    `json:"partId"`
	Mode      string `json:"mode"`
}

type HistoryDateData struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type StudioBatchActionRequest struct {
	Action     string   `json:"action"`
	DanmakuIDs []string `json:"danmakuIds"`
}

type StudioBatchActionData struct {
	Action         string   `json:"action"`
	RequestedCount int      `json:"requestedCount"`
	AffectedCount  int64    `json:"affectedCount"`
	NotFoundIDs    []string `json:"notFoundIds,omitempty"`
}

type realtimeDanmakuFrame struct {
	DanmakuID     string      `json:"danmakuId"`
	VideoUUID     string      `json:"videoUuid"`
	PartID        int         `json:"partId"`
	TimeSeconds   float64     `json:"timeSeconds"`
	Text          string      `json:"text"`
	Color         string      `json:"color"`
	Mode          string      `json:"mode"`
	FontSize      string      `json:"fontSize"`
	EnableRainbow bool        `json:"enableRainbow,omitempty"`
	Pool          string      `json:"pool"`
	Script        *ScriptData `json:"script,omitempty"`
	UpvoteCount   int64       `json:"upvoteCount"`
	CreatedAt     int64       `json:"createdAt"`
}

type maskJobRequestPayload struct {
	VideoUUID          string `json:"videoUuid"`
	PartID             int    `json:"partId"`
	DurationMs         int64  `json:"durationMs"`
	Mode               string `json:"mode"`
	UseBaseline        bool   `json:"useBaseline,omitempty"`
	RequestedByAccount string `json:"requestedByAccount"`
}

type Handlers struct {
	Store       api.Store
	Guard       Guard
	Responder   transport.Responder
	Admission   admission.Policy
	Audit       audit.Recorder
	Clock       clock.Source
	RuntimeCfg  runtimecfg.Reader
	Enqueuer    jobs.Enqueuer
	Realtime    realtime.Publisher
	Filter      contentfilter.Checker
	Permissions PermissionChecker
	Accounts    AccountDirectory
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/danmaku", Handle: h.Guard.Optional(h.list)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/danmaku", Handle: h.Guard.RequireActiveSession(h.emit)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/parts/{partId}/danmaku", Handle: h.Guard.Optional(h.listByPart)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/parts/{partId}/danmaku", Handle: h.Guard.RequireActiveSession(h.emitByPart)},
		{Method: http.MethodDelete, Path: "/api/v1/danmaku/{danmakuId}", Handle: h.Guard.RequireSession(h.deleteOwned)},
		{Method: http.MethodGet, Path: "/api/v1/admin/danmaku", Permission: permAdminModerate, Handle: h.Guard.RequirePermission(permAdminModerate, h.adminListDanmaku)},
		{Method: http.MethodPost, Path: "/api/v1/admin/danmaku/batch-delete", Permission: permAdminModerate, Handle: h.Guard.RequirePermission(permAdminModerate, h.adminBatchDeleteDanmaku)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/danmaku/{danmakuId}", Permission: permAdminModerate, Handle: h.Guard.RequirePermission(permAdminModerate, h.adminDelete)},
		{Method: http.MethodPost, Path: "/api/v1/admin/danmaku/migrate-parts", Permission: permAdminModerate, Handle: h.Guard.RequirePermission(permAdminModerate, h.adminMigrateParts)},
		{Method: http.MethodPut, Path: "/api/v1/danmaku/{danmakuId}/upvote", Handle: h.Guard.RequireActiveSession(h.upvote)},
		{Method: http.MethodDelete, Path: "/api/v1/danmaku/{danmakuId}/upvote", Handle: h.Guard.RequireSession(h.removeUpvote)},
		{Method: http.MethodPut, Path: "/api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks", Handle: h.Guard.RequireActiveSession(h.upsertMasks)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks", Handle: h.Guard.Optional(h.getMasks)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks/generate", Handle: h.Guard.RequireActiveSession(h.generateMasks)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/danmaku/history/dates", Handle: h.Guard.Optional(h.listHistoryDates)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/danmaku/history", Handle: h.Guard.Optional(h.listHistory)},
		{Method: http.MethodGet, Path: "/api/v1/studio/danmaku", Handle: h.Guard.RequireSession(h.searchStudio)},
		{Method: http.MethodPost, Path: "/api/v1/studio/danmaku/batch-action", Handle: h.Guard.RequireActiveSession(h.studioBatchAction)},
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

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) hasPermission(ctx context.Context, p access.Principal, code string) bool {
	if h.Permissions == nil {
		return false
	}
	ok, err := h.Permissions.AllowedPermission(ctx, p, code)
	return err == nil && ok
}

func (h Handlers) canPostPrivilegedPool(ctx context.Context, p access.Principal, pool string, cfg policy.Config) bool {
	if h.hasPermission(ctx, p, permAdminModerate) {
		return true
	}
	switch pool {
	case api.PoolAdvancedScript:
		if h.hasPermission(ctx, p, permAdvancedScript) {
			return true
		}
		if h.Accounts != nil && len(cfg.AdvancedScriptAllowedRoles) > 0 {
			if acct, ok, err := h.Accounts.ByAccountID(ctx, p.AccountID); err == nil && ok {
				if cfg.HasAllowedRole(acct.Roles) {
					return true
				}
			}
		}
	case api.PoolSubtitleProtected:
		if h.hasPermission(ctx, p, permSubtitlePool) {
			return true
		}
	}
	return false
}

func toScriptData(s *api.ScriptSpec) *ScriptData {
	if s == nil {
		return nil
	}
	return &ScriptData{
		X:           s.X,
		Y:           s.Y,
		EndX:        s.EndX,
		EndY:        s.EndY,
		DurationMs:  s.DurationMs,
		Opacity:     s.Opacity,
		FontFamily:  s.FontFamily,
		ZIndex:      s.ZIndex,
		Anchor:      s.Anchor,
		RotationDeg: s.RotationDeg,
	}
}

func toData(it api.Item, highThreshold int) DanmakuData {
	ts := ""
	if it.CreatedAt > 0 {
		ts = time.UnixMilli(it.CreatedAt).UTC().Format(time.RFC3339)
	}
	highWeight := it.HighWeight
	if highThreshold > 0 {
		highWeight = it.UpvoteCount >= int64(highThreshold)
	}
	return DanmakuData{
		DanmakuID:     it.DanmakuID,
		VideoUUID:     it.VideoUUID,
		PartID:        api.NormalizePartID(it.PartID),
		TimeSeconds:   it.TimeSeconds,
		Text:          it.Text,
		Color:         it.Color,
		Mode:          it.Mode,
		FontSize:      it.FontSize,
		EnableRainbow: it.EnableRainbow,
		Pool:          api.NormalizePool(it.Pool),
		Script:        toScriptData(it.Script),
		UpvoteCount:   it.UpvoteCount,
		ViewerUpvoted: it.ViewerUpvoted,
		HighWeight:    highWeight,
		DayKey:        it.DayKey,
		CreatedAt:     ts,
	}
}

func parsePositivePartID(raw string) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 1 || n > maxPartID {
		return 0, false
	}
	return n, true
}

func parseOptionalPartID(raw string) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 1, true
	}
	return parsePositivePartID(trimmed)
}

func validateScript(in *ScriptData) (*api.ScriptSpec, bool) {
	if in == nil {
		return nil, false
	}
	for _, coord := range []float64{in.X, in.Y, in.EndX, in.EndY} {
		if math.IsNaN(coord) || math.IsInf(coord, 0) || coord < -100 || coord > 200 {
			return nil, false
		}
	}
	if math.IsNaN(in.RotationDeg) || math.IsInf(in.RotationDeg, 0) || in.RotationDeg < -360 || in.RotationDeg > 360 {
		return nil, false
	}
	if in.DurationMs < 100 || in.DurationMs > 30000 {
		return nil, false
	}
	opacity := in.Opacity
	if opacity == 0 {
		opacity = 1.0
	}
	if math.IsNaN(opacity) || math.IsInf(opacity, 0) || opacity <= 0 || opacity > 1 {
		return nil, false
	}
	if in.ZIndex < 0 || in.ZIndex > 1000 {
		return nil, false
	}
	fontFamily := strings.TrimSpace(in.FontFamily)
	if fontFamily != "" && !fontFamilyRe.MatchString(fontFamily) {
		return nil, false
	}
	anchor := strings.TrimSpace(in.Anchor)
	if anchor == "" {
		anchor = "top_left"
	}
	switch anchor {
	case "top_left", "top_center", "top_right", "center", "bottom_left", "bottom_center", "bottom_right":
	default:
		return nil, false
	}
	return &api.ScriptSpec{
		X:           in.X,
		Y:           in.Y,
		EndX:        in.EndX,
		EndY:        in.EndY,
		DurationMs:  in.DurationMs,
		Opacity:     opacity,
		FontFamily:  fontFamily,
		ZIndex:      in.ZIndex,
		Anchor:      anchor,
		RotationDeg: in.RotationDeg,
	}, true
}

func (h Handlers) list(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	partID, ok := parseOptionalPartID(r.URL.Query().Get("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	h.listInternal(w, r, viewer, partID)
}

func (h Handlers) listByPart(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	partID, ok := parsePositivePartID(r.PathValue("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	h.listInternal(w, r, viewer, partID)
}

func (h Handlers) listInternal(w http.ResponseWriter, r *http.Request, viewer *access.Principal, partID int) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	q := api.RangeQuery{
		VideoRef:            ref,
		PartID:              partID,
		Limit:               500,
		HighUpvoteThreshold: cfg.HighUpvoteThreshold,
	}
	if viewer != nil {
		q.ViewerAccountID = viewer.AccountID
	}
	if rawPool := strings.TrimSpace(r.URL.Query().Get("pool")); rawPool != "" {
		if !api.ValidPool(rawPool) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
			return
		}
		q.Pool = rawPool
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
		out = append(out, toData(row, cfg.HighUpvoteThreshold))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) emit(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.emitInternal(w, r, p, 0)
}

func (h Handlers) emitByPart(w http.ResponseWriter, r *http.Request, p access.Principal) {
	partID, ok := parsePositivePartID(r.PathValue("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	h.emitInternal(w, r, p, partID)
}

func (h Handlers) emitInternal(w http.ResponseWriter, r *http.Request, p access.Principal, pathPartID int) {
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

	partID := pathPartID
	if pathPartID > 0 {
		if in.PartID != 0 && in.PartID != pathPartID {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
			return
		}
	} else {
		if in.PartID < 0 || in.PartID > maxPartID {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
			return
		}
		partID = api.NormalizePartID(in.PartID)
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

	pool := api.NormalizePool(strings.TrimSpace(in.Pool))
	if !api.ValidPool(pool) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	var scriptSpec *api.ScriptSpec
	if pool == api.PoolAdvancedScript {
		spec, ok := validateScript(in.Script)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_script")
			return
		}
		scriptSpec = spec
	} else if in.Script != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_script")
		return
	}

	// Scan text via optional contentfilter.checker@1 before persisting.
	if h.Filter != nil {
		decision := contentfilter.Check(r.Context(), h.Filter, text)
		switch decision.Action {
		case contentfilter.ActionReject, contentfilter.ActionSilentQueue:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.content_rejected")
			return
		case contentfilter.ActionMask, contentfilter.ActionPostThenReview:
			if trimmed := strings.TrimSpace(decision.Sanitized); trimmed != "" {
				text = trimmed
			}
		}
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "danmaku.rate_limited", nil)
		return
	}
	defer release()

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	privilegedAllowed := false
	if pool == api.PoolAdvancedScript || pool == api.PoolSubtitleProtected {
		privilegedAllowed = h.canPostPrivilegedPool(r.Context(), p, pool, cfg)
	}

	saved, err := h.Store.Emit(r.Context(), api.EmitInput{
		VideoRef:               ref,
		PartID:                 partID,
		AccountID:              p.AccountID,
		UID:                    p.UID,
		TimeSeconds:            in.TimeSeconds,
		Text:                   text,
		Color:                  strings.ToUpper(color),
		Mode:                   mode,
		FontSize:               fontSize,
		EnableRainbow:          in.EnableRainbow,
		Pool:                   pool,
		Script:                 scriptSpec,
		PrivilegedPoolAllowed:  privilegedAllowed,
		QuotasConfigured:       true,
		AdvancedQuotaPerVideo:  cfg.AdvancedScriptQuotaPerVideo,
		AdvancedQuotaPerUser:   cfg.AdvancedScriptQuotaPerUser,
		ProtectedQuotaPerVideo: cfg.ProtectedSubtitleQuotaPerVideo,
		StandardPoolLimit:      cfg.StandardPoolLimitPerPart,
		HighUpvoteThreshold:    cfg.HighUpvoteThreshold,
		Now:                    clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.publishRealtimeDanmaku(r.Context(), saved)
		h.Responder.Created(w, r, toData(saved, cfg.HighUpvoteThreshold))
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "danmaku.blocked")
	case errors.Is(err, api.ErrPoolForbidden):
		h.writeErr(w, r, http.StatusForbidden, "danmaku.pool_forbidden")
	case errors.Is(err, api.ErrQuotaExceeded):
		h.writeErr(w, r, http.StatusConflict, "danmaku.quota_exceeded")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

func (h Handlers) publishRealtimeDanmaku(ctx context.Context, saved api.Item) {
	if h.Realtime == nil || saved.VideoUUID == "" {
		return
	}
	payload, err := json.Marshal(realtimeDanmakuFrame{
		DanmakuID:     saved.DanmakuID,
		VideoUUID:     saved.VideoUUID,
		PartID:        api.NormalizePartID(saved.PartID),
		TimeSeconds:   saved.TimeSeconds,
		Text:          saved.Text,
		Color:         saved.Color,
		Mode:          saved.Mode,
		FontSize:      saved.FontSize,
		EnableRainbow: saved.EnableRainbow,
		Pool:          api.NormalizePool(saved.Pool),
		Script:        toScriptData(saved.Script),
		UpvoteCount:   saved.UpvoteCount,
		CreatedAt:     saved.CreatedAt,
	})
	if err != nil {
		return
	}
	// Realtime fan-out is best-effort after durable danmaku persistence.
	_ = realtime.PublishRoom(ctx, h.Realtime, realtimeChannelPrefix+saved.VideoUUID, realtimeEventNew, payload)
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

func (h Handlers) adminMigrateParts(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	limit := 1000
	if r.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
			return
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			var in MigratePartsRequest
			dec := json.NewDecoder(strings.NewReader(string(raw)))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil || in.Limit < 1 || in.Limit > 50000 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
				return
			}
			limit = in.Limit
		}
	}
	report, err := h.Store.MigrateLegacyPartIDs(r.Context(), limit)
	event := audit.Event{
		Action:  audit.Define("danmaku.admin.migrate_parts"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("danmaku_pool", "legacy_parts"),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, MigratePartsData{
		MatchedCount:   report.MatchedCount,
		ModifiedCount:  report.ModifiedCount,
		RemainingCount: report.RemainingCount,
	})
}

func (h Handlers) upvote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("danmakuId"))
	if id == "" {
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

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	state, err := h.Store.Upvote(r.Context(), id, p.AccountID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, UpvoteData{
			DanmakuID:     state.DanmakuID,
			UpvoteCount:   state.UpvoteCount,
			ViewerUpvoted: state.ViewerUpvoted,
			HighWeight:    state.UpvoteCount >= int64(cfg.HighUpvoteThreshold),
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "danmaku.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

func (h Handlers) removeUpvote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("danmakuId"))
	if id == "" {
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

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	state, err := h.Store.RemoveUpvote(r.Context(), id, p.AccountID)
	switch {
	case err == nil:
		h.Responder.OK(w, r, UpvoteData{
			DanmakuID:     state.DanmakuID,
			UpvoteCount:   state.UpvoteCount,
			ViewerUpvoted: state.ViewerUpvoted,
			HighWeight:    state.UpvoteCount >= int64(cfg.HighUpvoteThreshold),
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "danmaku.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

func (h Handlers) upsertMasks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	partID, ok := parsePositivePartID(r.PathValue("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	var in UpsertMasksRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	segs := make([]api.MaskSegment, 0, len(in.Segments))
	for _, s := range in.Segments {
		kfs := make([]api.MaskKeyframe, 0, len(s.Keyframes))
		for _, kf := range s.Keyframes {
			kfs = append(kfs, api.MaskKeyframe{
				TimeMs: kf.TimeMs,
				SVG:    kf.SVG,
			})
		}
		segs = append(segs, api.MaskSegment{
			SegmentIndex: s.SegmentIndex,
			Format:       s.Format,
			StartMs:      s.StartMs,
			EndMs:        s.EndMs,
			Keyframes:    kfs,
		})
	}
	clean, vErr := masksvg.ValidateSegments(in.Format, segs)
	if vErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_mask")
		return
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "danmaku.rate_limited", nil)
		return
	}
	defer release()

	isAdmin := h.hasPermission(r.Context(), p, permAdminModerate)
	meta, err := h.Store.UpsertMaskSegments(r.Context(), api.UpsertMasksInput{
		VideoRef:       ref,
		PartID:         partID,
		ActorAccountID: p.AccountID,
		IsAdmin:        isAdmin,
		Format:         in.Format,
		ReplaceAll:     in.ReplaceAll,
		Segments:       clean,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("danmaku.mask.upsert"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("danmaku_mask", fmt.Sprintf("%s:%d", ref, partID)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		etag := masksvg.ComputeETag(meta.VideoUUID, meta.PartID, meta.Version, clean)
		h.Responder.OK(w, r, UpsertMasksData{
			VideoUUID:    meta.VideoUUID,
			PartID:       meta.PartID,
			Version:      meta.Version,
			ETag:         etag,
			SegmentCount: meta.SegmentCount,
		})
	case errors.Is(err, api.ErrVideoNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "danmaku.forbidden")
	case errors.Is(err, api.ErrInvalidInput):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_mask")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

func (h Handlers) getMasks(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	partID, ok := parsePositivePartID(r.PathValue("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	q := api.MaskQuery{
		VideoRef: ref,
		PartID:   partID,
		Limit:    200,
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("fromMs")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		q.FromMs = &v
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("toMs")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		q.ToMs = &v
	}
	if q.FromMs != nil && q.ToMs != nil && *q.FromMs > *q.ToMs {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
		return
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		q.Limit = n
	}

	list, err := h.Store.ListMaskSegments(r.Context(), q)
	if errors.Is(err, api.ErrVideoNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	etag := masksvg.ComputeETag(list.VideoUUID, list.PartID, list.Version, list.Segments)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=60")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	segs := make([]MaskSegmentData, 0, len(list.Segments))
	for _, s := range list.Segments {
		kfs := make([]MaskKeyframeData, 0, len(s.Keyframes))
		for _, kf := range s.Keyframes {
			kfs = append(kfs, MaskKeyframeData{
				TimeMs: kf.TimeMs,
				SVG:    kf.SVG,
			})
		}
		segs = append(segs, MaskSegmentData{
			SegmentIndex: s.SegmentIndex,
			Format:       s.Format,
			StartMs:      s.StartMs,
			EndMs:        s.EndMs,
			Version:      s.Version,
			Keyframes:    kfs,
		})
	}
	h.Responder.OK(w, r, MaskListData{
		VideoUUID: list.VideoUUID,
		PartID:    list.PartID,
		Version:   list.Version,
		ETag:      etag,
		Segments:  segs,
	})
}

func etagMatches(headerVal, etag string) bool {
	if strings.TrimSpace(headerVal) == "" || etag == "" {
		return false
	}
	norm := func(s string) string {
		s = strings.TrimSpace(s)
		return strings.TrimPrefix(s, "W/")
	}
	target := norm(etag)
	for _, part := range strings.Split(headerVal, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" || norm(cand) == target {
			return true
		}
	}
	return false
}

func (h Handlers) generateMasks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	partID, ok := parsePositivePartID(r.PathValue("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	var in GenerateMaskRequest
	if r.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
			return
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			dec := json.NewDecoder(strings.NewReader(string(raw)))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
				return
			}
		}
	}
	if in.DurationMs < 0 || in.DurationMs > 24*60*60*1000 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	mode, ok := masksvg.ValidMode(in.Mode)
	if !ok {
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

	owner, err := h.Store.ResolveVideoOwnership(r.Context(), ref, p.AccountID)
	if errors.Is(err, api.ErrVideoNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	isAdmin := h.hasPermission(r.Context(), p, permAdminModerate)
	if !isAdmin && owner.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "danmaku.forbidden")
		return
	}
	if h.Enqueuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.jobs_unavailable")
		return
	}

	payload, err := json.Marshal(maskJobRequestPayload{
		VideoUUID:          owner.VideoUUID,
		PartID:             partID,
		DurationMs:         in.DurationMs,
		Mode:               mode,
		UseBaseline:        in.UseBaseline,
		RequestedByAccount: p.AccountID,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	jobID, err := h.Enqueuer.Enqueue(r.Context(), jobs.Request{
		Queue:       jobs.QueueGeneral,
		Kind:        api.JobKindGenerateMask,
		DedupeKey:   fmt.Sprintf("danmaku-mask:%s:%d", owner.VideoUUID, partID),
		Payload:     payload,
		RunAt:       clock.Now(h.Clock),
		MaxAttempts: 3,
	})
	event := audit.Event{
		Action:  audit.Define("danmaku.mask.generate"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("danmaku_mask", fmt.Sprintf("%s:%d", owner.VideoUUID, partID)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.Created(w, r, GenerateMaskData{
			JobID:     jobID,
			Status:    "queued",
			VideoUUID: owner.VideoUUID,
			PartID:    partID,
			Mode:      mode,
		})
	case errors.Is(err, jobs.ErrDuplicateJob):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "danmaku.mask_job_exists")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.jobs_unavailable")
	}
}

func (h Handlers) listHistoryDates(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	partID, ok := parseOptionalPartID(r.URL.Query().Get("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	limit := 90
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 366 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		limit = n
	}
	dates, err := h.Store.ListHistoryDates(r.Context(), ref, partID, limit)
	if errors.Is(err, api.ErrVideoNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	out := make([]HistoryDateData, 0, len(dates))
	for _, d := range dates {
		out = append(out, HistoryDateData{Date: d.Date, Count: d.Count})
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) listHistory(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_ref")
		return
	}
	rawDate := strings.TrimSpace(r.URL.Query().Get("date"))
	parsedDate, err := time.Parse("2006-01-02", rawDate)
	if err != nil || len(rawDate) != 10 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_date")
		return
	}
	partID, ok := parseOptionalPartID(r.URL.Query().Get("partId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
		return
	}
	limit := 500
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, aErr := strconv.Atoi(raw)
		if aErr != nil || n < 1 || n > 2000 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_range")
			return
		}
		limit = n
	}
	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	q := api.HistoryQuery{
		VideoRef:            ref,
		PartID:              partID,
		Date:                rawDate,
		EndOfDayExclusiveMs: parsedDate.UTC().Add(24 * time.Hour).UnixMilli(),
		Limit:               limit,
		HighUpvoteThreshold: cfg.HighUpvoteThreshold,
	}
	if viewer != nil {
		q.ViewerAccountID = viewer.AccountID
	}
	rows, err := h.Store.ListHistory(r.Context(), q)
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
		out = append(out, toData(row, cfg.HighUpvoteThreshold))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) searchStudio(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pageReq, fieldErrs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "desc")
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_pagination", fieldErrs...)
		return
	}
	videoRef := strings.TrimSpace(r.URL.Query().Get("videoRef"))
	partID := 0
	if rawPart := strings.TrimSpace(r.URL.Query().Get("partId")); rawPart != "" {
		parsed, ok := parsePositivePartID(rawPart)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
			return
		}
		partID = parsed
	}
	pool := strings.TrimSpace(r.URL.Query().Get("pool"))
	if pool != "" && !api.ValidPool(pool) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	keyword := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(keyword) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	rows, total, err := h.Store.SearchStudio(r.Context(), api.StudioSearchQuery{
		ActorAccountID:      p.AccountID,
		VideoRef:            videoRef,
		PartID:              partID,
		Query:               keyword,
		Pool:                pool,
		Page:                pageReq.Page,
		PageSize:            pageReq.PageSize,
		HighUpvoteThreshold: cfg.HighUpvoteThreshold,
	})
	switch {
	case err == nil:
		out := make([]DanmakuData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toData(row, cfg.HighUpvoteThreshold))
		}
		hasMore := int64(pageReq.Page)*int64(pageReq.PageSize) < total
		h.Responder.OK(w, r, out, &transport.Meta{
			Page: &transport.PageMeta{
				Page:     pageReq.Page,
				PageSize: pageReq.PageSize,
				Total:    total,
				HasMore:  hasMore,
			},
		})
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "danmaku.video_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "danmaku.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

func (h Handlers) studioBatchAction(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in StudioBatchActionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	action := strings.TrimSpace(in.Action)
	switch action {
	case api.BatchActionDelete, api.BatchActionProtect, api.BatchActionUnprotect:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_batch")
		return
	}
	if len(in.DanmakuIDs) == 0 || len(in.DanmakuIDs) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_batch")
		return
	}
	seen := make(map[string]bool, len(in.DanmakuIDs))
	ids := make([]string, 0, len(in.DanmakuIDs))
	for _, rawID := range in.DanmakuIDs {
		id := strings.TrimSpace(rawID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_batch")
		return
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "danmaku.rate_limited", nil)
		return
	}
	defer release()

	report, err := h.Store.BatchAction(r.Context(), api.BatchActionInput{
		ActorAccountID: p.AccountID,
		Action:         action,
		DanmakuIDs:     ids,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("danmaku.studio.batch_action"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("danmaku_batch", action),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, StudioBatchActionData{
			Action:         report.Action,
			RequestedCount: report.RequestedCount,
			AffectedCount:  report.AffectedCount,
			NotFoundIDs:    report.NotFoundIDs,
		})
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "danmaku.forbidden")
	case errors.Is(err, api.ErrInvalidInput):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_batch")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
	}
}

package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/policy"
)

type adminDanmakuStore interface {
	SearchAdmin(ctx context.Context, q api.AdminSearchQuery) ([]api.Item, int64, error)
	AdminBatchDelete(ctx context.Context, actorAccountID string, rawIDs []string, now int64) (api.BatchActionReport, error)
}

type AdminDanmakuData struct {
	DanmakuID     string      `json:"danmakuId"`
	VideoUUID     string      `json:"videoUuid,omitempty"`
	VideoID       int64       `json:"videoId,omitempty"`
	PartID        int         `json:"partId"`
	AuthorUID     int64       `json:"authorUid"`
	TimeSeconds   float64     `json:"timeSeconds"`
	Text          string      `json:"text"`
	Color         string      `json:"color"`
	Mode          string      `json:"mode"`
	FontSize      string      `json:"fontSize"`
	EnableRainbow bool        `json:"enableRainbow,omitempty"`
	Pool          string      `json:"pool"`
	Script        *ScriptData `json:"script,omitempty"`
	UpvoteCount   int64       `json:"upvoteCount"`
	HighWeight    bool        `json:"highWeight,omitempty"`
	DayKey        string      `json:"dayKey,omitempty"`
	CreatedAt     string      `json:"createdAt,omitempty"`
}

type AdminBatchDeleteDanmakuRequest struct {
	DanmakuIDs []string `json:"danmakuIds"`
}

func toAdminDanmakuData(item api.Item, threshold int) AdminDanmakuData {
	base := toData(item, threshold)
	return AdminDanmakuData{
		DanmakuID:     base.DanmakuID,
		VideoUUID:     base.VideoUUID,
		VideoID:       item.VideoID,
		PartID:        base.PartID,
		AuthorUID:     item.UID,
		TimeSeconds:   base.TimeSeconds,
		Text:          base.Text,
		Color:         base.Color,
		Mode:          base.Mode,
		FontSize:      base.FontSize,
		EnableRainbow: base.EnableRainbow,
		Pool:          base.Pool,
		Script:        base.Script,
		UpvoteCount:   base.UpvoteCount,
		HighWeight:    base.HighWeight,
		DayKey:        base.DayKey,
		CreatedAt:     base.CreatedAt,
	}
}

func (h Handlers) adminListDanmaku(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminDanmakuStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	pageReq, fieldErrs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "desc")
	if len(fieldErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_pagination", fieldErrs...)
		return
	}
	q := r.URL.Query()
	partID := 0
	if rawPart := strings.TrimSpace(q.Get("partId")); rawPart != "" {
		parsed, valid := parsePositivePartID(rawPart)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_part")
			return
		}
		partID = parsed
	}
	pool := strings.TrimSpace(q.Get("pool"))
	if pool != "" && !api.ValidPool(pool) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}
	var authorUID *int64
	if rawUID := strings.TrimSpace(q.Get("authorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
			return
		}
		authorUID = &uid
	}
	keyword := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(keyword) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_input")
		return
	}

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	rows, total, err := as.SearchAdmin(r.Context(), api.AdminSearchQuery{
		VideoRef:            strings.TrimSpace(q.Get("videoRef")),
		PartID:              partID,
		AuthorUID:           authorUID,
		Query:               keyword,
		Pool:                pool,
		Page:                pageReq.Page,
		PageSize:            pageReq.PageSize,
		HighUpvoteThreshold: cfg.HighUpvoteThreshold,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	out := make([]AdminDanmakuData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAdminDanmakuData(row, cfg.HighUpvoteThreshold))
	}
	h.Responder.OK(w, r, out, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pageReq.Page,
			PageSize: pageReq.PageSize,
			Total:    total,
			HasMore:  int64(pageReq.Page)*int64(pageReq.PageSize) < total,
		},
	})
}

func (h Handlers) adminBatchDeleteDanmaku(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminDanmakuStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	var in AdminBatchDeleteDanmakuRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.DanmakuIDs) == 0 || len(in.DanmakuIDs) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "danmaku.invalid_batch")
		return
	}
	report, err := as.AdminBatchDelete(r.Context(), p.AccountID, in.DanmakuIDs, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{
		Action:  audit.Define("danmaku.admin.batch_delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("danmaku_batch", strconv.Itoa(report.RequestedCount)),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "danmaku.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, StudioBatchActionData{
		Action:         report.Action,
		RequestedCount: report.RequestedCount,
		AffectedCount:  report.AffectedCount,
		NotFoundIDs:    report.NotFoundIDs,
	})
}

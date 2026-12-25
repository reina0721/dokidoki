package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
)

type adminSubtitleStore interface {
	ListAdminSubtitles(ctx context.Context, source, videoUUID, query string, contributorUID *int64, page, pageSize int) ([]api.Subtitle, int64, error)
}

func (h Handlers) adminListSubtitles(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminSubtitleStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_pagination", errs...)
		return
	}
	q := r.URL.Query()
	src := strings.ToLower(strings.TrimSpace(q.Get("source")))
	if src != "" && src != "all" && src != api.SourceAuthor && src != api.SourceCrowd && src != api.SourceASR {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	var contributorUID *int64
	if rawUID := strings.TrimSpace(q.Get("contributorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
			return
		}
		contributorUID = &uid
	}
	rows, total, err := as.ListAdminSubtitles(r.Context(), src, strings.TrimSpace(q.Get("videoUuid")), strings.TrimSpace(q.Get("q")), contributorUID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	out := make([]SubtitleData, 0, len(rows))
	for _, row := range rows {
		rawURL, vttURL, signErr := h.presignTrackURLs(r.Context(), row.RawObjectKey, row.VTTObjectKey)
		if signErr != nil {
			rawURL, vttURL = "", ""
		}
		out = append(out, toSubtitleData(row, rawURL, vttURL))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

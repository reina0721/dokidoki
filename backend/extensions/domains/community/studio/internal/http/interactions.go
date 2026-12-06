package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func (h Handlers) listInteractions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && kind != api.InteractionKindAll && kind != api.InteractionKindComment && kind != api.InteractionKindDanmaku {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	unreadOnly, _ := strconv.ParseBool(strings.TrimSpace(q.Get("unreadOnly")))
	rows, total, err := h.Store.ListInteractions(r.Context(), api.InteractionQuery{
		AuthorAccountID: p.AccountID,
		Kind:            kind,
		UnreadOnly:      unreadOnly,
		Query:           strings.TrimSpace(q.Get("q")),
		WorkRef:         strings.TrimSpace(q.Get("workRef")),
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]InteractionItemDTO, len(rows))
	for i, row := range rows {
		items[i] = toInteractionItemDTO(row)
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) batchModerateInteractions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in BatchModerateInteractionsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.ItemIDs) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	cfg := h.settings(r.Context())
	if len(in.ItemIDs) > cfg.MaxInteractionBatchItems {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.limit_exceeded")
		return
	}
	affected, err := h.Store.BatchModerateInteractions(r.Context(), p.AccountID, in.ItemIDs, in.Action, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, BatchModerateResultDTO{AffectedCount: affected})
}

func (h Handlers) getBlockedWords(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, err := h.Store.GetBlockedWords(r.Context(), p.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	words := cfg.Words
	if words == nil {
		words = []string{}
	}
	h.Responder.OK(w, r, BlockedWordsDTO{
		Words:     words,
		UpdatedAt: formatMillis(cfg.UpdatedAt),
	})
}

func (h Handlers) putBlockedWords(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in BlockedWordsDTO
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	cfg := h.settings(r.Context())
	if len(in.Words) > cfg.MaxBlockedWords {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.limit_exceeded")
		return
	}
	saved, err := h.Store.UpsertBlockedWords(r.Context(), p.AccountID, in.Words, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, BlockedWordsDTO{
		Words:     saved.Words,
		UpdatedAt: formatMillis(saved.UpdatedAt),
	})
}

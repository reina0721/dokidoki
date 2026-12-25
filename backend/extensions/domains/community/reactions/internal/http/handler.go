package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/internal/locales"
)

// Guard structurally matches sessionguard.decisions@1.0.0.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds all HTTP routes owned by domains.reactions.
type Handlers struct {
	Store     api.Store
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/reactions/{targetType}/{targetRef}", Handle: h.Guard.Optional(h.getSummary)},
		{Method: http.MethodPut, Path: "/api/v1/reactions/{targetType}/{targetRef}/{reactionKey}", Handle: h.Guard.RequireActiveSession(h.putReaction)},
		{Method: http.MethodDelete, Path: "/api/v1/reactions/{targetType}/{targetRef}/{reactionKey}", Handle: h.Guard.RequireSession(h.deleteReaction)},
		{Method: http.MethodPost, Path: "/api/v1/reactions/{targetType}/{targetRef}/coins", Handle: h.Guard.RequireActiveSession(h.tipCoins)},
		{Method: http.MethodPost, Path: "/api/v1/reactions/{targetType}/{targetRef}/triple", Handle: h.Guard.RequireActiveSession(h.triple)},
		{Method: http.MethodGet, Path: "/api/v1/me/likes", Handle: h.Guard.RequireSession(h.listMyLikes)},
		{Method: http.MethodGet, Path: "/api/v1/me/coins/wallet", Handle: h.Guard.RequireSession(h.getWallet)},
		{Method: http.MethodPost, Path: "/api/v1/me/coins/daily-grant", Handle: h.Guard.RequireActiveSession(h.claimDailyGrant)},
		{Method: http.MethodGet, Path: "/api/v1/me/coins/history", Handle: h.Guard.RequireSession(h.listMyCoins)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/likes", Handle: h.Guard.Optional(h.listUserLikes)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/coins", Handle: h.Guard.Optional(h.listUserCoins)},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/{uid}/coins/wallet", Permission: "admin.users.read", Handle: h.Guard.RequirePermission("admin.users.read", h.adminGetWallet)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/coins/grant", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminGrantCoins)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "reactions"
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

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "reactions.rate_limited", nil)
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrInvalidTargetType):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_target_type")
	case errors.Is(err, api.ErrInvalidTargetRef):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_target_ref")
	case errors.Is(err, api.ErrInvalidReactionKey):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_reaction_key")
	case errors.Is(err, api.ErrInvalidCoinAmount):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_coin_amount")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "reactions.target_not_found")
	case errors.Is(err, api.ErrUserNotFound):
		h.writeErr(w, r, http.StatusNotFound, "reactions.user_not_found")
	case errors.Is(err, api.ErrCannotCoinOwnWork):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.cannot_coin_own_work")
	case errors.Is(err, api.ErrCoinLimitReached):
		h.writeErr(w, r, http.StatusConflict, "reactions.coin_limit_reached")
	case errors.Is(err, api.ErrInsufficientCoins):
		h.writeErr(w, r, http.StatusConflict, "reactions.insufficient_coins")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "reactions.blocked")
	case errors.Is(err, api.ErrPrivacyRestricted):
		h.writeErr(w, r, http.StatusForbidden, "reactions.privacy_restricted")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
	}
}

func validTargetRef(ref string) bool {
	if ref == "" || utf8.RuneCountInString(ref) > api.MaxTargetRefRunes {
		return false
	}
	for _, r := range ref {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (h Handlers) parseTargetPath(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	targetType := strings.ToLower(strings.TrimSpace(r.PathValue("targetType")))
	if !api.ValidTargetType(targetType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_target_type")
		return "", "", false
	}
	targetRef := strings.TrimSpace(r.PathValue("targetRef"))
	if !validTargetRef(targetRef) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_target_ref")
		return "", "", false
	}
	return targetType, targetRef, true
}

func (h Handlers) parseOptionalTargetType(w http.ResponseWriter, r *http.Request) (string, bool) {
	raw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("targetType")))
	if raw == "" {
		return "", true
	}
	if !api.ValidTargetType(raw) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_target_type")
		return "", false
	}
	return raw, true
}

func (h Handlers) getSummary(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	targetType, targetRef, ok := h.parseTargetPath(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
		w.Header().Set("Cache-Control", "no-store")
	}
	summary, err := h.Store.GetSummary(r.Context(), targetType, targetRef, viewerID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toSummaryData(summary))
}

func (h Handlers) putReaction(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType, targetRef, ok := h.parseTargetPath(w, r)
	if !ok {
		return
	}
	key := strings.ToLower(strings.TrimSpace(r.PathValue("reactionKey")))
	if !api.ValidReactionKey(key) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_reaction_key")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	res, err := h.Store.AddReaction(r.Context(), api.ReactionMutationInput{
		TargetType:     targetType,
		TargetRef:      targetRef,
		ReactionKey:    key,
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, ReactionMutationData{
		Changed: res.Changed,
		Summary: toSummaryData(res.Summary),
	})
}

func (h Handlers) deleteReaction(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType, targetRef, ok := h.parseTargetPath(w, r)
	if !ok {
		return
	}
	key := strings.ToLower(strings.TrimSpace(r.PathValue("reactionKey")))
	if !api.ValidReactionKey(key) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_reaction_key")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	res, err := h.Store.RemoveReaction(r.Context(), api.ReactionMutationInput{
		TargetType:     targetType,
		TargetRef:      targetRef,
		ReactionKey:    key,
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, ReactionMutationData{
		Changed: res.Changed,
		Summary: toSummaryData(res.Summary),
	})
}

func (h Handlers) tipCoins(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType, targetRef, ok := h.parseTargetPath(w, r)
	if !ok {
		return
	}
	var in TipCoinsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.Amount < api.MinTipCoins || in.Amount > api.MaxTipCoins {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_coin_amount")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	res, err := h.Store.TipCoins(r.Context(), api.TipCoinsInput{
		TargetType:     targetType,
		TargetRef:      targetRef,
		Amount:         in.Amount,
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, TipCoinsData{
		TargetType:         res.TargetType,
		TargetID:           res.TargetID,
		Amount:             res.Amount,
		TotalCoinsGiven:    res.TotalCoinsGiven,
		Balance:            res.Balance,
		CreatorExpAdded:    res.CreatorExpAdded,
		RevenueWeightAdded: res.RevenueWeightAdded,
		LedgerEntryID:      res.LedgerEntryID,
		Summary:            toSummaryData(res.Summary),
	})
}

func (h Handlers) triple(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType, targetRef, ok := h.parseTargetPath(w, r)
	if !ok {
		return
	}
	var in TripleRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Draining empty triple request body keeps HTTP/1.1 connection reusable.
	}
	coins := in.Coins
	if coins == 0 {
		coins = api.DefaultTripleCoins
	}
	if coins < api.MinTipCoins || coins > api.MaxTipCoins {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_coin_amount")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	res, err := h.Store.Triple(r.Context(), api.TripleInput{
		TargetType:     targetType,
		TargetRef:      targetRef,
		Coins:          coins,
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, TripleData{
		Liked:           res.Liked,
		LikeAdded:       res.LikeAdded,
		Coined:          res.Coined,
		CoinsAdded:      res.CoinsAdded,
		TotalCoinsGiven: res.TotalCoinsGiven,
		Balance:         res.Balance,
		Favorited:       res.Favorited,
		FavoriteID:      res.FavoriteID,
		FavoriteAdded:   res.FavoriteAdded,
		Summary:         toSummaryData(res.Summary),
	})
}

func (h Handlers) getWallet(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	wallet, err := h.Store.GetWallet(r.Context(), p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, CoinWalletData{
		AccountID:              wallet.AccountID,
		UID:                    wallet.UID,
		Balance:                wallet.Balance,
		TotalEarned:            wallet.TotalEarned,
		TotalSpent:             wallet.TotalSpent,
		CreatorExp:             wallet.CreatorExp,
		CreatorRevenueWeight:   wallet.CreatorRevenueWeight,
		LastDailyGrantDate:     wallet.LastDailyGrantDate,
		DailyGrantClaimedToday: wallet.DailyGrantClaimedToday,
		UpdatedAt:              wallet.UpdatedAt,
	})
}

func (h Handlers) claimDailyGrant(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	res, err := h.Store.ClaimDailyGrant(r.Context(), p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, DailyGrantData{
		Granted:   res.Granted,
		Amount:    res.Amount,
		Balance:   res.Balance,
		GrantDate: res.GrantDate,
	})
}

func (h Handlers) listMyLikes(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	filterType, ok := h.parseOptionalTargetType(w, r)
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListMyLikes(r.Context(), api.SelfHistoryQuery{
		AccountID:  p.AccountID,
		TargetType: filterType,
		Page:       pg.Page,
		PageSize:   pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toLikedWorkList(rows), &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listMyCoins(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	filterType, ok := h.parseOptionalTargetType(w, r)
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"lastCoinedAt"}, "lastCoinedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListMyCoinHistory(r.Context(), api.SelfHistoryQuery{
		AccountID:  p.AccountID,
		TargetType: filterType,
		Page:       pg.Page,
		PageSize:   pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCoinHistoryList(rows), &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listUserLikes(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_uid")
		return
	}
	filterType, ok := h.parseOptionalTargetType(w, r)
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
		w.Header().Set("Cache-Control", "no-store")
	}
	rows, total, err := h.Store.ListUserLikes(r.Context(), api.PublicHistoryQuery{
		TargetUID:       uid,
		ViewerAccountID: viewerID,
		TargetType:      filterType,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toLikedWorkList(rows), &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listUserCoins(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_uid")
		return
	}
	filterType, ok := h.parseOptionalTargetType(w, r)
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"lastCoinedAt"}, "lastCoinedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
		w.Header().Set("Cache-Control", "no-store")
	}
	rows, total, err := h.Store.ListUserCoinHistory(r.Context(), api.PublicHistoryQuery{
		TargetUID:       uid,
		ViewerAccountID: viewerID,
		TargetType:      filterType,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCoinHistoryList(rows), &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminGetWallet(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_uid")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	wallet, err := h.Store.GetWalletByUID(r.Context(), uid, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, CoinWalletData{
		AccountID:              wallet.AccountID,
		UID:                    wallet.UID,
		Balance:                wallet.Balance,
		TotalEarned:            wallet.TotalEarned,
		TotalSpent:             wallet.TotalSpent,
		CreatorExp:             wallet.CreatorExp,
		CreatorRevenueWeight:   wallet.CreatorRevenueWeight,
		LastDailyGrantDate:     wallet.LastDailyGrantDate,
		DailyGrantClaimedToday: wallet.DailyGrantClaimedToday,
		UpdatedAt:              wallet.UpdatedAt,
	})
}

func (h Handlers) adminGrantCoins(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_uid")
		return
	}
	var in AdminGrantCoinsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.Amount < api.MinAdminGrantCoins || in.Amount > api.MaxAdminGrantCoins {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_coin_amount")
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > api.MaxGrantReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "reactions.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "reactions.service_unavailable")
		return
	}
	res, err := h.Store.AdminGrantCoins(r.Context(), api.AdminGrantInput{
		TargetUID:      uid,
		Amount:         in.Amount,
		Reason:         reason,
		AdminAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("reactions.admin.coin_grant"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrUserNotFound) || errors.Is(err, api.ErrInvalidCoinAmount) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; committed grant already succeeded.
	h.Responder.OK(w, r, AdminGrantCoinsData{
		AccountID:     res.AccountID,
		UID:           res.UID,
		Amount:        res.Amount,
		Balance:       res.Balance,
		TotalEarned:   res.TotalEarned,
		LedgerEntryID: res.LedgerEntryID,
		Reason:        res.Reason,
		GrantedAt:     res.GrantedAt,
	})
}

package httpapi

import (
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

func (h Handlers) createSponsorshipTier(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateSponsorshipTierRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	tier, err := h.Store.CreateSponsorshipTier(r.Context(), api.CreateTierInput{
		CreatorAccountID:      p.AccountID,
		CreatorUID:            p.UID,
		Name:                  in.Name,
		Description:           in.Description,
		PriceCents:            in.PriceCents,
		Currency:              in.Currency,
		Rank:                  in.Rank,
		AllowOriginalDownload: in.AllowOriginalDownload,
		Perks:                 in.Perks,
		Active:                in.Active,
		Now:                   clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toSponsorshipTierData(tier))
}

func (h Handlers) listMySponsorshipTiers(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	tiers, err := h.Store.ListCreatorTiers(r.Context(), p.AccountID, false)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]SponsorshipTierData, 0, len(tiers))
	for _, t := range tiers {
		out = append(out, toSponsorshipTierData(t))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) updateSponsorshipTier(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tierID := strings.TrimSpace(r.PathValue("tierId"))
	if tierID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	var in UpdateSponsorshipTierRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	tier, err := h.Store.UpdateSponsorshipTier(r.Context(), api.UpdateTierInput{
		TierID:                tierID,
		CreatorAccountID:      p.AccountID,
		Name:                  in.Name,
		Description:           in.Description,
		PriceCents:            in.PriceCents,
		Rank:                  in.Rank,
		AllowOriginalDownload: in.AllowOriginalDownload,
		Perks:                 in.Perks,
		Active:                in.Active,
		Now:                   clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toSponsorshipTierData(tier))
}

func (h Handlers) deleteSponsorshipTier(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tierID := strings.TrimSpace(r.PathValue("tierId"))
	if tierID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	if err := h.Store.DeleteSponsorshipTier(r.Context(), p.AccountID, tierID); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) listCreatorPublicTiers(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	tiers, err := h.Store.ListCreatorTiers(r.Context(), creator.AccountID, true)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]SponsorshipTierData, 0, len(tiers))
	for _, t := range tiers {
		out = append(out, toSponsorshipTierData(t))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) subscribeSponsorship(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	var in SubscribeSponsorshipRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	autoRenew := true
	if in.AutoRenew != nil {
		autoRenew = *in.AutoRenew
	}
	res, err := h.Store.SubscribeSponsorship(r.Context(), api.SubscribeInput{
		SubscriberAccountID: p.AccountID,
		SubscriberUID:       p.UID,
		CreatorAccountID:    creator.AccountID,
		CreatorUID:          creator.UID,
		TierID:              in.TierID,
		AutoRenew:           autoRenew,
		IdempotencyKey:      in.IdempotencyKey,
		Now:                 clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	data := SponsorshipMutationData{
		Sponsorship:       toSponsorshipData(res.Sponsorship, nil),
		TxID:              res.TxID,
		OrderID:           res.OrderID,
		GrossCents:        res.GrossCents,
		PlatformFeeCents:  res.PlatformFeeCents,
		NetCents:          res.NetCents,
		BuyerBalanceAfter: res.BuyerBalanceAfter,
		Idempotent:        res.Idempotent,
	}
	if res.Idempotent {
		h.Responder.OK(w, r, data)
		return
	}
	h.Responder.Created(w, r, data)
}

func (h Handlers) cancelSponsorship(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	subID := strings.TrimSpace(r.PathValue("sponsorshipId"))
	if subID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	sub, err := h.Store.CancelSponsorship(r.Context(), p.AccountID, subID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toSponsorshipData(sub, nil))
}

func (h Handlers) renewSponsorship(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	subID := strings.TrimSpace(r.PathValue("sponsorshipId"))
	if subID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	var in RenewSponsorshipRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	res, err := h.Store.RenewSponsorship(r.Context(), p.AccountID, subID, in.IdempotencyKey, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, SponsorshipMutationData{
		Sponsorship:       toSponsorshipData(res.Sponsorship, nil),
		TxID:              res.TxID,
		OrderID:           res.OrderID,
		GrossCents:        res.GrossCents,
		PlatformFeeCents:  res.PlatformFeeCents,
		NetCents:          res.NetCents,
		BuyerBalanceAfter: res.BuyerBalanceAfter,
		Idempotent:        res.Idempotent,
	})
}

func (h Handlers) listMySponsorships(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"updatedAt"}, "updatedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	items, total, err := h.Store.ListMySponsorships(r.Context(), api.SponsorshipListQuery{
		AccountID: p.AccountID,
		Status:    r.URL.Query().Get("status"),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(items))
	for _, s := range items {
		ids = append(ids, s.CreatorAccountID)
	}
	cards := h.hydrateProfileCards(r.Context(), ids)
	out := make([]SponsorshipData, 0, len(items))
	for _, s := range items {
		out = append(out, toSponsorshipData(s, cards))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listCreatorSubscribers(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"updatedAt"}, "updatedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	items, total, err := h.Store.ListCreatorSubscribers(r.Context(), api.SponsorshipListQuery{
		AccountID: p.AccountID,
		Status:    r.URL.Query().Get("status"),
		TierID:    r.URL.Query().Get("tierId"),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(items))
	for _, s := range items {
		ids = append(ids, s.SubscriberAccountID)
	}
	cards := h.hydrateProfileCards(r.Context(), ids)
	out := make([]SponsorshipData, 0, len(items))
	for _, s := range items {
		out = append(out, toSponsorshipData(s, cards))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func toSponsorshipTierData(t api.SponsorshipTier) SponsorshipTierData {
	return SponsorshipTierData{
		TierID:                t.TierID,
		CreatorUID:            t.CreatorUID,
		Name:                  t.Name,
		Description:           t.Description,
		PriceCents:            t.PriceCents,
		Currency:              t.Currency,
		Rank:                  t.Rank,
		AllowOriginalDownload: t.AllowOriginalDownload,
		Perks:                 t.Perks,
		Active:                t.Active,
		CreatedAt:             t.CreatedAt,
		UpdatedAt:             t.UpdatedAt,
	}
}

func toSponsorshipData(s api.Sponsorship, cards map[string]ProfileCard) SponsorshipData {
	out := SponsorshipData{
		SponsorshipID:         s.SponsorshipID,
		SubscriberUID:         s.SubscriberUID,
		CreatorUID:            s.CreatorUID,
		TierID:                s.TierID,
		TierName:              s.TierName,
		TierRank:              s.TierRank,
		PriceCents:            s.PriceCents,
		Currency:              s.Currency,
		AllowOriginalDownload: s.AllowOriginalDownload,
		Status:                s.Status,
		AutoRenew:             s.AutoRenew,
		CurrentPeriodStart:    s.CurrentPeriodStart,
		CurrentPeriodEnd:      s.CurrentPeriodEnd,
		GraceEndsAt:           s.GraceEndsAt,
		CanceledAt:            s.CanceledAt,
		RenewalCount:          s.RenewalCount,
		CreatedAt:             s.CreatedAt,
		UpdatedAt:             s.UpdatedAt,
	}
	if cards != nil {
		if c, ok := cards[s.SubscriberAccountID]; ok {
			out.SubscriberNickname = c.Nickname
			out.SubscriberAvatar = c.Avatar
			if out.SubscriberUID == 0 {
				out.SubscriberUID = c.UID
			}
		}
		if c, ok := cards[s.CreatorAccountID]; ok {
			out.CreatorNickname = c.Nickname
			out.CreatorAvatar = c.Avatar
			if out.CreatorUID == 0 {
				out.CreatorUID = c.UID
			}
		}
	}
	return out
}

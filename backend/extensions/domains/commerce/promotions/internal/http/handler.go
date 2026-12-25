// Package httpapi adapts domains.promotions brand-deal matchmaking, escrow lifecycle,
// self-serve native promotion campaigns, event tracking, and viewer negative feedback
// onto transport.http.routes@1.
package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/locales"
)

const (
	permPromotionsWrite = "admin.commerce.promotions.write"

	defaultCreativeMaxBytes int64 = 5 << 20
	hardCreativeMaxBytes    int64 = 20 << 20
)

var (
	auditDealFund        = audit.Define("promotions.brand_deal.fund")
	auditDealAccept      = audit.Define("promotions.brand_deal.accept")
	auditDealCancel      = audit.Define("promotions.brand_deal.cancel")
	auditDealResolve     = audit.Define("promotions.brand_deal.resolve")
	auditCampaignCreate  = audit.Define("promotions.campaign.create")
	auditCampaignComp    = audit.Define("promotions.campaign.complete")
	auditCampaignApprove = audit.Define("promotions.campaign.approve")
	auditCampaignReject  = audit.Define("promotions.campaign.reject")
	auditCampaignPause   = audit.Define("promotions.campaign.admin_pause")
	auditBriefTakedown   = audit.Define("promotions.brand_deal.brief_takedown")
)

// Guard structurally matches sessionguard.decisions@1.0.0.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// AccountSummary structurally matches accounts.directory@1.0.0.
type AccountSummary = domain.AccountSummary

// AccountDirectory structurally matches accounts.directory@1.0.0.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// ProfileCard structurally matches profiles.cards@1.0.0.
type ProfileCard = domain.ProfileCard

// ProfileCards structurally matches profiles.cards@1.0.0.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.0.0.
type DirectUploadGrant = domain.DirectUploadGrant

// PurposeUploadSigner structurally matches assets.purpose-upload@1.0.0.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// Handlers binds all 28 HTTP routes owned by domains.promotions.
type Handlers struct {
	Store         api.Store
	Accounts      AccountDirectory
	Profiles      ProfileCards
	PurposeUpload PurposeUploadSigner
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

// Register contributes all domains.promotions HTTP routes to transport.http.routes@1.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// Official Brand Sponsorship Briefs & Deal Matchmaking with Escrow
		{Method: http.MethodPost, Path: "/api/v1/brand-deals/briefs", Handle: h.Guard.RequireActiveSession(h.createBrief)},
		{Method: http.MethodGet, Path: "/api/v1/brand-deals/briefs", Handle: h.Guard.Optional(h.listBriefs)},
		{Method: http.MethodGet, Path: "/api/v1/brand-deals/briefs/{briefId}", Handle: h.Guard.Optional(h.getBrief)},
		{Method: http.MethodPatch, Path: "/api/v1/brand-deals/briefs/{briefId}", Handle: h.Guard.RequireActiveSession(h.updateBrief)},
		{Method: http.MethodPost, Path: "/api/v1/brand-deals/briefs/{briefId}/quotes", Handle: h.Guard.RequireActiveSession(h.submitQuote)},
		{Method: http.MethodGet, Path: "/api/v1/brand-deals", Handle: h.Guard.RequireSession(h.listDeals)},
		{Method: http.MethodGet, Path: "/api/v1/brand-deals/{dealId}", Handle: h.Guard.RequireSession(h.getDeal)},
		{Method: http.MethodPost, Path: "/api/v1/brand-deals/{dealId}/fund", Handle: h.Guard.RequireActiveSession(h.fundDeal)},
		{Method: http.MethodPost, Path: "/api/v1/brand-deals/{dealId}/submit-deliverable", Handle: h.Guard.RequireActiveSession(h.submitDeliverable)},
		{Method: http.MethodPost, Path: "/api/v1/brand-deals/{dealId}/accept", Handle: h.Guard.RequireActiveSession(h.acceptDeliverable)},
		{Method: http.MethodPost, Path: "/api/v1/brand-deals/{dealId}/dispute", Handle: h.Guard.RequireActiveSession(h.disputeDeal)},
		{Method: http.MethodPost, Path: "/api/v1/brand-deals/{dealId}/cancel", Handle: h.Guard.RequireActiveSession(h.cancelDeal)},
		{Method: http.MethodGet, Path: "/api/v1/admin/brand-deals", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminListDeals)},
		{Method: http.MethodGet, Path: "/api/v1/admin/brand-deals/briefs", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminListBriefs)},
		{Method: http.MethodPost, Path: "/api/v1/admin/brand-deals/briefs/{briefId}/takedown", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminTakedownBrief)},
		{Method: http.MethodGet, Path: "/api/v1/admin/brand-deals/{dealId}", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminGetDeal)},
		{Method: http.MethodPost, Path: "/api/v1/admin/brand-deals/{dealId}/resolve", Permission: permPromotionsWrite, Handle: h.Guard.RequireBearerOnly(permPromotionsWrite, h.adminResolveDeal)},

		// Self-Serve Native Feed Promotions & Negative Feedback
		{Method: http.MethodPost, Path: "/api/v1/promotions/creative-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createCreativeUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/promotions/campaigns", Handle: h.Guard.RequireActiveSession(h.createCampaign)},
		{Method: http.MethodGet, Path: "/api/v1/promotions/campaigns", Handle: h.Guard.RequireSession(h.listMyCampaigns)},
		{Method: http.MethodGet, Path: "/api/v1/promotions/campaigns/{campaignId}", Handle: h.Guard.RequireSession(h.getMyCampaign)},
		{Method: http.MethodPatch, Path: "/api/v1/promotions/campaigns/{campaignId}", Handle: h.Guard.RequireActiveSession(h.updateCampaign)},
		{Method: http.MethodPost, Path: "/api/v1/promotions/campaigns/{campaignId}/pause", Handle: h.Guard.RequireActiveSession(h.pauseCampaign)},
		{Method: http.MethodPost, Path: "/api/v1/promotions/campaigns/{campaignId}/resume", Handle: h.Guard.RequireActiveSession(h.resumeCampaign)},
		{Method: http.MethodPost, Path: "/api/v1/promotions/campaigns/{campaignId}/complete", Handle: h.Guard.RequireActiveSession(h.completeCampaign)},
		{Method: http.MethodGet, Path: "/api/v1/admin/promotions/campaigns", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminListCampaigns)},
		{Method: http.MethodPost, Path: "/api/v1/admin/promotions/campaigns/{campaignId}/approve", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminApproveCampaign)},
		{Method: http.MethodPost, Path: "/api/v1/admin/promotions/campaigns/{campaignId}/reject", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminRejectCampaign)},
		{Method: http.MethodPost, Path: "/api/v1/admin/promotions/campaigns/{campaignId}/pause", Permission: permPromotionsWrite, Handle: h.Guard.RequirePermission(permPromotionsWrite, h.adminPauseCampaign)},
		{Method: http.MethodPost, Path: "/api/v1/promotions/events", Handle: h.Guard.Optional(h.recordEvent)},
		{Method: http.MethodPost, Path: "/api/v1/promotions/feedback", Handle: h.Guard.RequireActiveSession(h.addNegativeFeedback)},
		{Method: http.MethodGet, Path: "/api/v1/promotions/feedback", Handle: h.Guard.RequireSession(h.listNegativeFeedback)},
		{Method: http.MethodDelete, Path: "/api/v1/promotions/feedback/{feedbackId}", Handle: h.Guard.RequireSession(h.deleteNegativeFeedback)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "promotions"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "promotions.rate_limited", nil)
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrDisabled):
		h.writeErr(w, r, http.StatusServiceUnavailable, "promotions.disabled")
	case errors.Is(err, api.ErrNativeAdsDisabled):
		h.writeErr(w, r, http.StatusServiceUnavailable, "promotions.native_ads_disabled")
	case errors.Is(err, api.ErrSettlementUnavailable):
		h.writeErr(w, r, http.StatusServiceUnavailable, "promotions.settlement_unavailable")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
	case errors.Is(err, api.ErrInvalidCurrency):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_currency")
	case errors.Is(err, api.ErrInvalidBudget):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_budget")
	case errors.Is(err, api.ErrInvalidBid):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_bid")
	case errors.Is(err, api.ErrInvalidSchedule):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_schedule")
	case errors.Is(err, api.ErrInvalidLandingURL):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_landing_url")
	case errors.Is(err, api.ErrInvalidWorkRef):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_work_ref")
	case errors.Is(err, api.ErrBriefNotFound):
		h.writeErr(w, r, http.StatusNotFound, "promotions.brief_not_found")
	case errors.Is(err, api.ErrBriefNotOpen):
		h.writeErr(w, r, http.StatusConflict, "promotions.brief_not_open")
	case errors.Is(err, api.ErrSelfQuoteNotAllowed):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.self_quote_not_allowed")
	case errors.Is(err, api.ErrDealNotFound):
		h.writeErr(w, r, http.StatusNotFound, "promotions.deal_not_found")
	case errors.Is(err, api.ErrDealForbidden):
		h.writeErr(w, r, http.StatusForbidden, "promotions.deal_forbidden")
	case errors.Is(err, api.ErrInvalidDealState):
		h.writeErr(w, r, http.StatusConflict, "promotions.invalid_deal_state")
	case errors.Is(err, api.ErrWorkAlreadyDisclosed):
		h.writeErr(w, r, http.StatusConflict, "promotions.work_already_disclosed")
	case errors.Is(err, api.ErrInsufficientBalance):
		h.writeErr(w, r, http.StatusConflict, "promotions.insufficient_balance")
	case errors.Is(err, api.ErrCampaignNotFound):
		h.writeErr(w, r, http.StatusNotFound, "promotions.campaign_not_found")
	case errors.Is(err, api.ErrCampaignForbidden):
		h.writeErr(w, r, http.StatusForbidden, "promotions.campaign_forbidden")
	case errors.Is(err, api.ErrInvalidCampaignState):
		h.writeErr(w, r, http.StatusConflict, "promotions.invalid_campaign_state")
	case errors.Is(err, api.ErrInvalidFeedbackScope):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_feedback_scope")
	case errors.Is(err, api.ErrFeedbackNotFound):
		h.writeErr(w, r, http.StatusNotFound, "promotions.feedback_not_found")
	case errors.Is(err, api.ErrInvalidEventType):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_event_type")
	case errors.Is(err, api.ErrInvalidImpressionTok):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_impression_token")
	case errors.Is(err, api.ErrExpiredImpressionTok):
		h.writeErr(w, r, http.StatusConflict, "promotions.expired_impression_token")
	case errors.Is(err, api.ErrBudgetExhausted):
		h.writeErr(w, r, http.StatusConflict, "promotions.budget_exhausted")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "promotions.service_unavailable")
	}
}

func (h Handlers) requireStore(w http.ResponseWriter, r *http.Request) bool {
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "promotions.service_unavailable")
		return false
	}
	return true
}

func (h Handlers) admit(w http.ResponseWriter, r *http.Request, class admission.Class, subject admission.Subject) (func(), bool) {
	rel, ok, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, class, subject)
	if !ok {
		h.writeRateLimited(w, r, retryAfter)
		return nil, false
	}
	return rel, true
}

func (h Handlers) resolveUID(ctx context.Context, p access.Principal) int64 {
	if p.UID > 0 {
		return p.UID
	}
	if h.Accounts == nil || strings.TrimSpace(p.AccountID) == "" {
		return 0
	}
	acct, found, err := h.Accounts.ByAccountID(ctx, p.AccountID)
	if err != nil || !found {
		return 0
	}
	return acct.UID
}

func (h Handlers) hydrateProfiles(ctx context.Context, accountIDs []string) map[string]ProfileCard {
	if h.Profiles == nil || len(accountIDs) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(accountIDs))
	unique := make([]string, 0, len(accountIDs))
	for _, id := range accountIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		unique = append(unique, trimmed)
	}
	if len(unique) == 0 {
		return nil
	}
	cards, err := h.Profiles.BatchByAccountIDs(ctx, unique)
	if err != nil {
		return nil
	}
	return cards
}

func (h Handlers) emitAudit(ctx context.Context, action audit.Action, actorID string, object audit.Reference, outcome audit.Outcome) {
	// Advisory audit emission leaves already-committed business responses intact.
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  action,
		Actor:   audit.UUID(actorID),
		Object:  object,
		Outcome: outcome,
	})
}

func parsePageParams(r *http.Request) (int, int, bool) {
	q := r.URL.Query()
	page := 1
	pageSize := 20
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return 0, 0, false
		}
		page = v
	}
	if raw := strings.TrimSpace(q.Get("pageSize")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			return 0, 0, false
		}
		pageSize = v
	}
	return page, pageSize, true
}

func buildPageMeta(page, pageSize int, total int64) *transport.Meta {
	hasMore := int64(page*pageSize) < total
	return &transport.Meta{
		Page: &transport.PageMeta{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			HasMore:  hasMore,
		},
	}
}

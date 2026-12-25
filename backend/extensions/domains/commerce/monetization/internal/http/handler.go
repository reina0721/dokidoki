package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"net/http"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/locales"
)

const (
	PermWalletWrite     = "admin.commerce.wallet.write"
	PermIncentivesWrite = "admin.commerce.incentives.write"
	PermIncentivesRead  = "admin.commerce.incentives.read"
)

var (
	auditWalletAdminCredit    = audit.Define("monetization.wallet.admin_credit")
	auditWalletAdminDebit     = audit.Define("monetization.wallet.admin_debit")
	auditRefundDisputeResolve = audit.Define("monetization.refund_dispute.resolve")
	auditIncentiveTelemetry   = audit.Define("monetization.incentives.telemetry")
	auditIncentiveRun         = audit.Define("monetization.incentives.run")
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

// Handlers binds all 26 HTTP routes owned by domains.monetization.
type Handlers struct {
	Store      api.Store
	Checkout   billing.CheckoutProvider
	Accounts   AccountDirectory
	Profiles   ProfileCards
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

// Register contributes all domains.monetization HTTP routes to transport.http.routes@1.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// Core Wallet, Admin Top-Up/Debit, Global Ledger/Orders, Refund Dispute Resolution & Signed Payment Callback
		{Method: http.MethodGet, Path: "/api/v1/me/commerce/wallet", Handle: h.Guard.RequireSession(h.getMyWallet)},
		{Method: http.MethodGet, Path: "/api/v1/admin/commerce/wallets/{uid}", Permission: PermWalletWrite, Handle: h.Guard.RequirePermission(PermWalletWrite, h.adminGetWallet)},
		{Method: http.MethodPost, Path: "/api/v1/admin/commerce/wallets/{uid}/credit", Permission: PermWalletWrite, Handle: h.Guard.RequireBearerOnly(PermWalletWrite, h.adminCreditWallet)},
		{Method: http.MethodPost, Path: "/api/v1/admin/commerce/wallets/{uid}/debit", Permission: PermWalletWrite, Handle: h.Guard.RequireBearerOnly(PermWalletWrite, h.adminDebitWallet)},
		{Method: http.MethodGet, Path: "/api/v1/admin/commerce/ledger", Permission: PermWalletWrite, Handle: h.Guard.RequirePermission(PermWalletWrite, h.adminListLedger)},
		{Method: http.MethodGet, Path: "/api/v1/admin/commerce/orders", Permission: PermWalletWrite, Handle: h.Guard.RequirePermission(PermWalletWrite, h.adminListOrders)},
		{Method: http.MethodGet, Path: "/api/v1/admin/commerce/refund-disputes", Permission: PermWalletWrite, Handle: h.Guard.RequireBearerOnly(PermWalletWrite, h.adminListRefundDisputes)},
		{Method: http.MethodPost, Path: "/api/v1/admin/commerce/orders/{orderId}/resolve-refund-dispute", Permission: PermWalletWrite, Handle: h.Guard.RequireBearerOnly(PermWalletWrite, h.adminResolveRefundDispute)},
		{Method: http.MethodPost, Path: "/api/v1/commerce/payments/callback", Handle: http.HandlerFunc(h.paymentCallback)},

		// §14.1 Item 1: Single Tip / Charging & Thank-You Leaderboards
		{Method: http.MethodPost, Path: "/api/v1/monetization/charges", Handle: h.Guard.RequireActiveSession(h.createCharge)},
		{Method: http.MethodGet, Path: "/api/v1/monetization/charges/{orderId}", Handle: h.Guard.RequireSession(h.getCharge)},
		{Method: http.MethodGet, Path: "/api/v1/monetization/creators/{uid}/thank-you-board", Handle: h.Guard.Optional(h.getCreatorThankYouBoard)},
		{Method: http.MethodGet, Path: "/api/v1/monetization/works/{workKind}/{workId}/thank-you-board", Handle: h.Guard.Optional(h.getWorkThankYouBoard)},

		// §14.1 Item 2: Creator Monthly Tiered Sponsorships
		{Method: http.MethodPost, Path: "/api/v1/creator/sponsorship-tiers", Handle: h.Guard.RequireActiveSession(h.createSponsorshipTier)},
		{Method: http.MethodGet, Path: "/api/v1/creator/sponsorship-tiers", Handle: h.Guard.RequireSession(h.listMySponsorshipTiers)},
		{Method: http.MethodPatch, Path: "/api/v1/creator/sponsorship-tiers/{tierId}", Handle: h.Guard.RequireActiveSession(h.updateSponsorshipTier)},
		{Method: http.MethodDelete, Path: "/api/v1/creator/sponsorship-tiers/{tierId}", Handle: h.Guard.RequireActiveSession(h.deleteSponsorshipTier)},
		{Method: http.MethodGet, Path: "/api/v1/creators/{uid}/sponsorship-tiers", Handle: h.Guard.Optional(h.listCreatorPublicTiers)},
		{Method: http.MethodPost, Path: "/api/v1/creators/{uid}/sponsorships", Handle: h.Guard.RequireActiveSession(h.subscribeSponsorship)},
		{Method: http.MethodPost, Path: "/api/v1/me/sponsorships/{sponsorshipId}/cancel", Handle: h.Guard.RequireSession(h.cancelSponsorship)},
		{Method: http.MethodPost, Path: "/api/v1/me/sponsorships/{sponsorshipId}/renew", Handle: h.Guard.RequireActiveSession(h.renewSponsorship)},
		{Method: http.MethodGet, Path: "/api/v1/me/sponsorships", Handle: h.Guard.RequireSession(h.listMySponsorships)},
		{Method: http.MethodGet, Path: "/api/v1/creator/sponsorships/subscribers", Handle: h.Guard.RequireSession(h.listCreatorSubscribers)},

		// §14.1 Item 3: Platform Traffic-Sharing Creator Incentive Periodic Settlement
		{Method: http.MethodPost, Path: "/api/v1/admin/monetization/incentives/telemetry", Permission: PermIncentivesWrite, Handle: h.Guard.RequireBearerOnly(PermIncentivesWrite, h.adminIngestTelemetry)},
		{Method: http.MethodPost, Path: "/api/v1/admin/monetization/incentives/runs", Permission: PermIncentivesWrite, Handle: h.Guard.RequireBearerOnly(PermIncentivesWrite, h.adminTriggerIncentiveRun)},
		{Method: http.MethodGet, Path: "/api/v1/admin/monetization/incentives/runs", Permission: PermIncentivesRead, Handle: h.Guard.RequireBearerOnly(PermIncentivesRead, h.adminListIncentiveRuns)},
		{Method: http.MethodGet, Path: "/api/v1/admin/monetization/incentives/runs/{runId}/statements", Permission: PermIncentivesRead, Handle: h.Guard.RequirePermission(PermIncentivesRead, h.adminListRunStatements)},
		{Method: http.MethodGet, Path: "/api/v1/creator/incentives/statements", Handle: h.Guard.RequireSession(h.listCreatorIncentiveStatements)},

		// §14.1 Item 4: Multi-Creator Co-Authored Work Split Ledger
		{Method: http.MethodPut, Path: "/api/v1/creator/works/{workKind}/{workId}/split-agreement", Handle: h.Guard.RequireActiveSession(h.proposeSplitAgreement)},
		{Method: http.MethodGet, Path: "/api/v1/creator/works/{workKind}/{workId}/split-agreement", Handle: h.Guard.RequireSession(h.getWorkSplitAgreement)},
		{Method: http.MethodPost, Path: "/api/v1/me/split-agreements/{agreementId}/respond", Handle: h.Guard.RequireActiveSession(h.respondSplitAgreement)},
		{Method: http.MethodGet, Path: "/api/v1/me/split-agreements", Handle: h.Guard.RequireSession(h.listMySplitAgreements)},
		{Method: http.MethodGet, Path: "/api/v1/creator/split-ledger", Handle: h.Guard.RequireSession(h.listCreatorSplitLedger)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "monetization"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "monetization.rate_limited", nil)
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrFeatureDisabled):
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.feature_disabled")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
	case errors.Is(err, api.ErrInvalidAmount), errors.Is(err, billing.ErrInvalidAmount):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_amount")
	case errors.Is(err, api.ErrInvalidCurrency), errors.Is(err, billing.ErrInvalidCurrency):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_currency")
	case errors.Is(err, api.ErrInvalidIdempotencyKey):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_idempotency_key")
	case errors.Is(err, api.ErrIdempotencyConflict):
		h.writeErr(w, r, http.StatusConflict, "monetization.idempotency_conflict")
	case errors.Is(err, api.ErrInsufficientFunds):
		h.writeErr(w, r, http.StatusConflict, "monetization.insufficient_funds")
	case errors.Is(err, api.ErrOrderNotFound):
		h.writeErr(w, r, http.StatusNotFound, "monetization.order_not_found")
	case errors.Is(err, api.ErrInvalidOrderState):
		h.writeErr(w, r, http.StatusConflict, "monetization.invalid_order_state")
	case errors.Is(err, api.ErrAmountMismatch):
		h.writeErr(w, r, http.StatusConflict, "monetization.amount_mismatch")
	case errors.Is(err, api.ErrEscrowNotFound):
		h.writeErr(w, r, http.StatusNotFound, "monetization.escrow_not_found")
	case errors.Is(err, api.ErrInvalidEscrowState):
		h.writeErr(w, r, http.StatusConflict, "monetization.invalid_escrow_state")
	case errors.Is(err, api.ErrChargeOutOfRange):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.charge_amount_out_of_range")
	case errors.Is(err, api.ErrCannotTipSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.cannot_tip_self")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "monetization.forbidden")
	case errors.Is(err, api.ErrTierNotFound):
		h.writeErr(w, r, http.StatusNotFound, "monetization.tier_not_found")
	case errors.Is(err, api.ErrTierLimitReached):
		h.writeErr(w, r, http.StatusConflict, "monetization.tier_limit_reached")
	case errors.Is(err, api.ErrTierRankConflict):
		h.writeErr(w, r, http.StatusConflict, "monetization.tier_rank_conflict")
	case errors.Is(err, api.ErrTierInactive):
		h.writeErr(w, r, http.StatusConflict, "monetization.tier_inactive")
	case errors.Is(err, api.ErrTierHasSubscribers):
		h.writeErr(w, r, http.StatusConflict, "monetization.tier_has_active_subscribers")
	case errors.Is(err, api.ErrCannotSponsorSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.cannot_sponsor_self")
	case errors.Is(err, api.ErrSponsorshipNotFound):
		h.writeErr(w, r, http.StatusNotFound, "monetization.sponsorship_not_found")
	case errors.Is(err, api.ErrInvalidPeriodKey):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_period_key")
	case errors.Is(err, api.ErrInvalidSplitRules), errors.Is(err, billing.ErrInvalidSplitRule):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_split_rules")
	case errors.Is(err, api.ErrInvalidSplitParty):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_split_participant")
	case errors.Is(err, api.ErrWorkNotFound):
		h.writeErr(w, r, http.StatusNotFound, "monetization.work_not_found")
	case errors.Is(err, api.ErrSplitNotFound):
		h.writeErr(w, r, http.StatusNotFound, "monetization.split_agreement_not_found")
	case errors.Is(err, api.ErrInvalidSplitState):
		h.writeErr(w, r, http.StatusConflict, "monetization.invalid_split_state")
	case errors.Is(err, api.ErrInvalidCallbackSig), errors.Is(err, billing.ErrInvalidSignature):
		h.writeErr(w, r, http.StatusUnauthorized, "monetization.invalid_callback_signature")
	case errors.Is(err, api.ErrCallbackUnavailable), errors.Is(err, billing.ErrUnavailable):
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.callback_unavailable")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
	}
}

func (h Handlers) parseUID(w http.ResponseWriter, r *http.Request, param string) (int64, bool) {
	uid, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_uid")
		return 0, false
	}
	return uid, true
}

func (h Handlers) resolveAccountByUID(w http.ResponseWriter, r *http.Request, uid int64) (AccountSummary, bool) {
	if h.Accounts == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return AccountSummary{}, false
	}
	acct, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return AccountSummary{}, false
	}
	if !found || acct.AccountID == "" {
		h.writeErr(w, r, http.StatusNotFound, "monetization.user_not_found")
		return AccountSummary{}, false
	}
	return acct, true
}

func (h Handlers) hydrateProfileCards(ctx context.Context, accountIDs []string) map[string]ProfileCard {
	if h.Profiles == nil || len(accountIDs) == 0 {
		return nil
	}
	cards, err := h.Profiles.BatchByAccountIDs(ctx, accountIDs)
	if err != nil {
		return nil
	}
	return cards
}

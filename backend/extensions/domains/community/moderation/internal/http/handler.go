// Package httpapi implements the HTTP transport handlers for domains.moderation.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/locales"
)

const (
	permWordsManage   = "admin.moderation.words.manage"
	permCasesReview   = "admin.moderation.cases.review"
	permQAManage      = "admin.moderation.qa.manage"
	permUsersRestrict = "admin.moderation.users.restrict"
	permAppealsReview = "admin.moderation.appeals.review"
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = domain.AccountSummary

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// GovernanceGuard structurally matches accounts.governance-guard@1.0.0.
type GovernanceGuard interface {
	CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (string, error)
	CheckRoleAssignment(ctx context.Context, actorAccountID string, targetUID int64, nextRoles []string) (string, error)
	IsProtectedRole(roleName string) bool
}

// Handlers binds all 38 HTTP endpoints owned by domains.moderation.
type Handlers struct {
	Engine     api.Engine
	Accounts   AccountDirectory
	Guard      Guard
	Responder  transport.Responder
	Admission  admission.Policy
	Clock      clock.Source
	Governance GovernanceGuard
}

// Register contributes all HTTP routes owned by domains.moderation.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// 1. Tiered Sensitive Words Management & Dry-Run Testing
		{Method: http.MethodGet, Path: "/api/v1/admin/moderation/sensitive-words", Permission: permWordsManage, Handle: h.Guard.RequirePermission(permWordsManage, h.adminListSensitiveWords)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/sensitive-words", Permission: permWordsManage, Handle: h.Guard.RequirePermission(permWordsManage, h.adminCreateSensitiveWord)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/sensitive-words/import", Permission: permWordsManage, Handle: h.Guard.RequirePermission(permWordsManage, h.adminImportSensitiveWords)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/moderation/sensitive-words/{wordId}", Permission: permWordsManage, Handle: h.Guard.RequirePermission(permWordsManage, h.adminUpdateSensitiveWord)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/moderation/sensitive-words/{wordId}", Permission: permWordsManage, Handle: h.Guard.RequirePermission(permWordsManage, h.adminDeleteSensitiveWord)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/sensitive-words/test", Permission: permWordsManage, Handle: h.Guard.RequirePermission(permWordsManage, h.adminTestSensitiveWords)},

		// 2. Priority Dispatch Queue, Atomic Lease Lock, Adjudication & QA Sampling
		{Method: http.MethodGet, Path: "/api/v1/admin/moderation/cases", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminListCases)},
		{Method: http.MethodGet, Path: "/api/v1/admin/moderation/cases/{caseId}", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminGetCaseDetail)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/cases/{caseId}/claim", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminClaimCase)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/cases/{caseId}/release", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminReleaseCase)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/cases/{caseId}/resolve", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminResolveCase)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/cases/{caseId}/reopen", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminReopenCase)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/cases/batch-resolve", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminBatchResolveCases)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/qa-samples/draw", Permission: permQAManage, Handle: h.Guard.RequirePermission(permQAManage, h.adminDrawQASamples)},
		{Method: http.MethodGet, Path: "/api/v1/admin/moderation/qa-samples", Permission: permQAManage, Handle: h.Guard.RequirePermission(permQAManage, h.adminListQASamples)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moderation/qa-samples/{sampleId}/review", Permission: permQAManage, Handle: h.Guard.RequirePermission(permQAManage, h.adminReviewQASample)},

		// 3. Full-Scenario User Reports
		{Method: http.MethodPost, Path: "/api/v1/reports", Handle: h.Guard.RequireActiveSession(h.submitReport)},
		{Method: http.MethodGet, Path: "/api/v1/me/reports", Handle: h.Guard.RequireSession(h.listMyReports)},

		// 4. Fine-Grained Single-Capability Restrictions
		{Method: http.MethodGet, Path: "/api/v1/admin/users/{uid}/capability-restrictions", Permission: permUsersRestrict, Handle: h.Guard.RequirePermission(permUsersRestrict, h.adminListUserRestrictions)},
		{Method: http.MethodPut, Path: "/api/v1/admin/users/{uid}/capability-restrictions", Permission: permUsersRestrict, Handle: h.Guard.RequirePermission(permUsersRestrict, h.adminSetUserRestriction)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/users/{uid}/capability-restrictions/{capability}", Permission: permUsersRestrict, Handle: h.Guard.RequirePermission(permUsersRestrict, h.adminRevokeUserRestriction)},
		{Method: http.MethodGet, Path: "/api/v1/me/restrictions", Handle: h.Guard.RequireSession(h.listMyRestrictions)},

		// 5. Credit Score, Ledger, Penalty Notices, Evidence Appeals & Monthly Transparency
		{Method: http.MethodGet, Path: "/api/v1/me/credit-score", Handle: h.Guard.RequireSession(h.getMyCreditScore)},
		{Method: http.MethodGet, Path: "/api/v1/me/credit-score/ledger", Handle: h.Guard.RequireSession(h.listMyCreditLedger)},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/{uid}/governance", Permission: permUsersRestrict, Handle: h.Guard.RequirePermission(permUsersRestrict, h.adminGetUserGovernance)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/credit-score/adjust", Permission: permUsersRestrict, Handle: h.Guard.RequirePermission(permUsersRestrict, h.adminAdjustCreditScore)},
		{Method: http.MethodGet, Path: "/api/v1/me/penalties", Handle: h.Guard.RequireSession(h.listMyPenalties)},
		{Method: http.MethodPost, Path: "/api/v1/me/appeals", Handle: h.Guard.RequireActiveSession(h.submitAppeal)},
		{Method: http.MethodGet, Path: "/api/v1/me/appeals", Handle: h.Guard.RequireSession(h.listMyAppeals)},
		{Method: http.MethodGet, Path: "/api/v1/admin/appeals", Permission: permAppealsReview, Handle: h.Guard.RequirePermission(permAppealsReview, h.adminListAppeals)},
		{Method: http.MethodPost, Path: "/api/v1/admin/appeals/{appealId}/resolve", Permission: permAppealsReview, Handle: h.Guard.RequirePermission(permAppealsReview, h.adminResolveAppeal)},
		{Method: http.MethodGet, Path: "/api/v1/governance/transparency/{month}", Handle: h.Guard.Optional(h.getMonthlyTransparency)},

		// 6. Crowdsourced Discipline Jury
		{Method: http.MethodPost, Path: "/api/v1/jury/apply", Handle: h.Guard.RequireActiveSession(h.applyJury)},
		{Method: http.MethodGet, Path: "/api/v1/me/jury/status", Handle: h.Guard.RequireSession(h.getMyJuryStatus)},
		{Method: http.MethodGet, Path: "/api/v1/admin/jury/cases", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminListJuryCases)},
		{Method: http.MethodPost, Path: "/api/v1/admin/jury/cases", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminCreateJuryCase)},
		{Method: http.MethodPost, Path: "/api/v1/admin/jury/cases/{juryCaseId}/override", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminOverrideJuryCase)},
		{Method: http.MethodGet, Path: "/api/v1/jury/cases/next", Handle: h.Guard.RequireActiveSession(h.nextJuryCase)},
		{Method: http.MethodPost, Path: "/api/v1/jury/cases/{juryCaseId}/vote", Handle: h.Guard.RequireActiveSession(h.voteJuryCase)},

		// 7. Community Notes & Cross-Perspective Bridging Consensus
		{Method: http.MethodPost, Path: "/api/v1/community-notes", Handle: h.Guard.RequireActiveSession(h.createCommunityNote)},
		{Method: http.MethodGet, Path: "/api/v1/community-notes/{targetType}/{targetRef}", Handle: h.Guard.Optional(h.listCommunityNotes)},
		{Method: http.MethodPost, Path: "/api/v1/community-notes/{noteId}/rate", Handle: h.Guard.RequireActiveSession(h.rateCommunityNote)},
		{Method: http.MethodGet, Path: "/api/v1/admin/community-notes", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminListCommunityNotes)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/community-notes/{noteId}", Permission: permCasesReview, Handle: h.Guard.RequirePermission(permCasesReview, h.adminOverrideCommunityNote)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "moderation"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "moderation.rate_limited", nil)
}

func (h Handlers) admitWrite(w http.ResponseWriter, r *http.Request, subject string, class admission.Class) (func(), bool) {
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, class, admission.VerifiedUUID(subject))
	if !allowed {
		h.writeRateLimited(w, r, retrySec)
		return nil, false
	}
	return release, true
}

func (h Handlers) decodeOptionalBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		if r.Body != nil {
			// Empty optional request body requires no decoding after discarding remaining bytes.
			_, _ = io.Copy(io.Discard, r.Body)
		}
		return true
	}
	return h.Responder.Decode(w, r, dst)
}

func (h Handlers) parseOffsetPage(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	page, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.invalid_pagination", errs...)
		return 0, 0, false
	}
	return page.Page, page.PageSize, true
}

func pageMeta(page, pageSize int, total int64) *transport.Meta {
	return &transport.Meta{
		Page: &transport.PageMeta{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			HasMore:  int64(page*pageSize) < total,
		},
	}
}

func (h Handlers) resolveUIDTarget(w http.ResponseWriter, r *http.Request, fallbackAccountID string) (string, int64, bool) {
	rawUID := strings.TrimSpace(r.PathValue("uid"))
	uid, err := strconv.ParseInt(rawUID, 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.invalid_input")
		return "", 0, false
	}
	if h.Accounts != nil {
		acct, found, lookupErr := h.Accounts.ByUID(r.Context(), uid)
		if lookupErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
			return "", 0, false
		}
		if !found || strings.TrimSpace(acct.AccountID) == "" {
			h.writeErr(w, r, http.StatusNotFound, "moderation.user_not_found")
			return "", 0, false
		}
		return acct.AccountID, acct.UID, true
	}
	accID := strings.TrimSpace(fallbackAccountID)
	if accID == "" {
		accID = fmt.Sprintf("uid:%d", uid)
	}
	return accID, uid, true
}

func (h Handlers) writeEngineErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "moderation.not_found")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "moderation.target_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "moderation.forbidden")
	case errors.Is(err, api.ErrCapabilityDenied):
		h.writeErr(w, r, http.StatusForbidden, "moderation.capability_denied")
	case errors.Is(err, api.ErrJuryIneligible):
		h.writeErr(w, r, http.StatusForbidden, "moderation.jury_ineligible")
	case errors.Is(err, api.ErrJurySelfJudge):
		h.writeErr(w, r, http.StatusForbidden, "moderation.jury_self_judge")
	case errors.Is(err, api.ErrCannotRateOwnNote):
		h.writeErr(w, r, http.StatusForbidden, "moderation.cannot_rate_own_note")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.invalid_input")
	case errors.Is(err, api.ErrLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.limit_exceeded")
	case errors.Is(err, api.ErrAppealExpired):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.appeal_expired")
	case errors.Is(err, api.ErrLeaseConflict):
		h.writeErr(w, r, http.StatusConflict, "moderation.lease_conflict")
	case errors.Is(err, api.ErrDuplicateReport):
		h.writeErr(w, r, http.StatusConflict, "moderation.duplicate_report")
	case errors.Is(err, api.ErrDuplicateWord):
		h.writeErr(w, r, http.StatusConflict, "moderation.duplicate_word")
	case errors.Is(err, api.ErrDuplicateAppeal):
		h.writeErr(w, r, http.StatusConflict, "moderation.duplicate_appeal")
	case errors.Is(err, api.ErrAlreadyVoted):
		h.writeErr(w, r, http.StatusConflict, "moderation.already_voted")
	case errors.Is(err, api.ErrAlreadyRated):
		h.writeErr(w, r, http.StatusConflict, "moderation.already_rated")
	case errors.Is(err, api.ErrInvalidState):
		h.writeErr(w, r, http.StatusConflict, "moderation.invalid_state")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "moderation.conflict")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
	}
}

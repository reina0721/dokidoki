// Package httpapi implements the HTTP transport handlers for domains.cocreate.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/locales"
)

const (
	maxRequestBodyBytes = 2 << 20
	millisPerDay        = int64(24 * time.Hour / time.Millisecond)
	defaultPollImageMax = 10 * 1024 * 1024
	hardPollImageMax    = 20 * 1024 * 1024
)

var (
	auditPollClose    = audit.Define("cocreate.poll.close")
	auditDebateSettle = audit.Define("cocreate.debate.settle")
	auditFormClose    = audit.Define("cocreate.form.close")
	auditFormExport   = audit.Define("cocreate.form.export")
	auditRemixDelete  = audit.Define("cocreate.remix.delete")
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

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = domain.ProfileCard

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.
type DirectUploadGrant = domain.DirectUploadGrant

// PurposeUploadSigner structurally matches assets.purpose-upload@1.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// EmbedLookup structurally matches content.embed-lookup@1.
type EmbedLookup interface {
	BatchResolveEmbeds(ctx context.Context, viewerAccountID string, refs []content.EmbedRef) (map[string]content.EmbedCard, error)
}

// WorkLookup structurally matches space.work-lookup@1.
type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

// Handlers binds all HTTP endpoints owned by domains.cocreate.
type Handlers struct {
	Store         api.Store
	Accounts      AccountDirectory
	Profiles      ProfileCards
	PurposeUpload PurposeUploadSigner
	Objects       objectstore.Store
	Jobs          jobs.Enqueuer
	Realtime      realtime.Publisher
	Embeds        EmbedLookup
	Works         WorkLookup
	ContentFilter contentfilter.Checker
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

// Register contributes all 30 HTTP endpoints owned by domains.cocreate.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// 1. Single/Multi-Choice Text & Image Polls
		{Method: http.MethodPost, Path: "/api/v1/polls/image-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createPollImageUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/polls", Handle: h.Guard.RequireActiveSession(h.createPoll)},
		{Method: http.MethodGet, Path: "/api/v1/polls", Handle: h.Guard.Optional(h.listPolls)},
		{Method: http.MethodGet, Path: "/api/v1/polls/{pollId}", Handle: h.Guard.Optional(h.getPoll)},
		{Method: http.MethodPost, Path: "/api/v1/polls/{pollId}/vote", Handle: h.Guard.RequireActiveSession(h.castPollVote)},
		{Method: http.MethodPost, Path: "/api/v1/polls/{pollId}/close", Handle: h.Guard.RequireActiveSession(h.closePoll)},
		{Method: http.MethodGet, Path: "/api/v1/polls/{pollId}/voters", Handle: h.Guard.Optional(h.listPollVoters)},

		// 2. Red/Blue Stance PK Debates
		{Method: http.MethodPost, Path: "/api/v1/debates", Handle: h.Guard.RequireActiveSession(h.createDebate)},
		{Method: http.MethodGet, Path: "/api/v1/debates", Handle: h.Guard.Optional(h.listDebates)},
		{Method: http.MethodGet, Path: "/api/v1/debates/{debateId}", Handle: h.Guard.Optional(h.getDebate)},
		{Method: http.MethodPost, Path: "/api/v1/debates/{debateId}/settle", Handle: h.Guard.RequireActiveSession(h.settleDebate)},
		{Method: http.MethodPut, Path: "/api/v1/debates/{debateId}/stance", Handle: h.Guard.RequireActiveSession(h.pickDebateStance)},
		{Method: http.MethodGet, Path: "/api/v1/debates/{debateId}/comments", Handle: h.Guard.Optional(h.listDebateComments)},
		{Method: http.MethodPost, Path: "/api/v1/debates/{debateId}/comments", Handle: h.Guard.RequireActiveSession(h.createDebateComment)},
		{Method: http.MethodGet, Path: "/api/v1/debates/{debateId}/danmaku", Handle: h.Guard.Optional(h.listDebateDanmaku)},
		{Method: http.MethodPost, Path: "/api/v1/debates/{debateId}/danmaku", Handle: h.Guard.RequireActiveSession(h.createDebateDanmaku)},

		// 3. Structured Questionnaires & Event Registration
		{Method: http.MethodPost, Path: "/api/v1/forms", Handle: h.Guard.RequireActiveSession(h.createForm)},
		{Method: http.MethodGet, Path: "/api/v1/forms", Handle: h.Guard.Optional(h.listForms)},
		{Method: http.MethodGet, Path: "/api/v1/forms/{formId}", Handle: h.Guard.Optional(h.getForm)},
		{Method: http.MethodPatch, Path: "/api/v1/forms/{formId}", Handle: h.Guard.RequireActiveSession(h.patchForm)},
		{Method: http.MethodPost, Path: "/api/v1/forms/{formId}/close", Handle: h.Guard.RequireActiveSession(h.closeForm)},
		{Method: http.MethodPost, Path: "/api/v1/forms/{formId}/submissions", Handle: h.Guard.RequireActiveSession(h.submitForm)},
		{Method: http.MethodGet, Path: "/api/v1/forms/{formId}/submissions", Handle: h.Guard.RequireSession(h.listFormSubmissions)},
		{Method: http.MethodDelete, Path: "/api/v1/forms/{formId}/my-submission", Handle: h.Guard.RequireSession(h.cancelMyFormSubmission)},
		{Method: http.MethodPost, Path: "/api/v1/forms/{formId}/exports", Handle: h.Guard.RequireActiveSession(h.createFormExport)},
		{Method: http.MethodGet, Path: "/api/v1/forms/{formId}/exports/{exportId}", Handle: h.Guard.RequireSession(h.getFormExport)},

		// 4. Community Relay & Parent-Child Remix Graph
		{Method: http.MethodPost, Path: "/api/v1/remixes", Handle: h.Guard.RequireActiveSession(h.createRemix)},
		{Method: http.MethodDelete, Path: "/api/v1/remixes/{workKind}/{workId}", Handle: h.Guard.RequireSession(h.deleteRemix)},
		{Method: http.MethodGet, Path: "/api/v1/remixes/{workKind}/{workId}/lineage", Handle: h.Guard.Optional(h.getRemixLineage)},
		{Method: http.MethodGet, Path: "/api/v1/remixes/{workKind}/{workId}/tree", Handle: h.Guard.Optional(h.getRemixTree)},

		// 5. Admin moderation endpoints
		{Method: http.MethodGet, Path: "/api/v1/admin/cocreate/polls", Permission: permCocreateModerate, Handle: h.Guard.RequirePermission(permCocreateModerate, h.adminListPolls)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/cocreate/polls/{pollId}", Permission: permCocreateModerate, Handle: h.Guard.RequirePermission(permCocreateModerate, h.adminDeletePoll)},
		{Method: http.MethodGet, Path: "/api/v1/admin/cocreate/debates", Permission: permCocreateModerate, Handle: h.Guard.RequirePermission(permCocreateModerate, h.adminListDebates)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/cocreate/debates/{debateId}", Permission: permCocreateModerate, Handle: h.Guard.RequirePermission(permCocreateModerate, h.adminDeleteDebate)},
		{Method: http.MethodGet, Path: "/api/v1/admin/cocreate/forms", Permission: permCocreateModerate, Handle: h.Guard.RequirePermission(permCocreateModerate, h.adminListForms)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/cocreate/forms/{formId}", Permission: permCocreateModerate, Handle: h.Guard.RequirePermission(permCocreateModerate, h.adminDeleteForm)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "cocreate"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UTC().UnixMilli()
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) ensureEnabled(w http.ResponseWriter, r *http.Request) (config.Settings, bool) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "cocreate.disabled")
		return cfg, false
	}
	return cfg, true
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) admitWrite(w http.ResponseWriter, r *http.Request, subject string) (func(), bool) {
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(subject))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retrySec, "cocreate.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) decodeRequiredJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "cocreate.invalid_input")
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "cocreate.invalid_input")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "cocreate.invalid_input")
		return false
	}
	return true
}

func (h Handlers) decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "cocreate.invalid_input")
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return true
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "cocreate.invalid_input")
		return false
	}
	return true
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	var cd *api.CooldownError
	if errors.As(err, &cd) {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, cd.RetryAfterSeconds, "cocreate.debate_switch_cooldown", nil)
		return
	}
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "cocreate.forbidden")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "cocreate.conflict")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "cocreate.asset_ownership_mismatch")
	case errors.Is(err, api.ErrPollClosed):
		h.writeErr(w, r, http.StatusConflict, "cocreate.poll_closed")
	case errors.Is(err, api.ErrPollAlreadyVoted):
		h.writeErr(w, r, http.StatusConflict, "cocreate.poll_already_voted")
	case errors.Is(err, api.ErrPollAnonymous):
		h.writeErr(w, r, http.StatusForbidden, "cocreate.poll_anonymous")
	case errors.Is(err, api.ErrDebateClosed):
		h.writeErr(w, r, http.StatusConflict, "cocreate.debate_closed")
	case errors.Is(err, api.ErrDebateAlreadySettled):
		h.writeErr(w, r, http.StatusConflict, "cocreate.debate_already_settled")
	case errors.Is(err, api.ErrDebateStanceRequired):
		h.writeErr(w, r, http.StatusConflict, "cocreate.debate_stance_required")
	case errors.Is(err, api.ErrDebateStanceMismatch):
		h.writeErr(w, r, http.StatusForbidden, "cocreate.debate_stance_mismatch")
	case errors.Is(err, api.ErrDebateSwitchCooldown):
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, 60, "cocreate.debate_switch_cooldown", nil)
	case errors.Is(err, api.ErrFormClosed):
		h.writeErr(w, r, http.StatusConflict, "cocreate.form_closed")
	case errors.Is(err, api.ErrFormNotOpenYet):
		h.writeErr(w, r, http.StatusConflict, "cocreate.form_not_open_yet")
	case errors.Is(err, api.ErrFormAlreadySubmitted):
		h.writeErr(w, r, http.StatusConflict, "cocreate.form_already_submitted")
	case errors.Is(err, api.ErrQuotaExhausted):
		h.writeErr(w, r, http.StatusConflict, "cocreate.quota_exhausted")
	case errors.Is(err, api.ErrRemixCycle):
		h.writeErr(w, r, http.StatusConflict, "cocreate.remix_cycle")
	case errors.Is(err, api.ErrRemixDepthExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.remix_depth_exceeded")
	case errors.Is(err, api.ErrRemixAlreadyLinked):
		h.writeErr(w, r, http.StatusConflict, "cocreate.remix_already_linked")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "cocreate.service_unavailable")
	}
}

func (h Handlers) recordAudit(ctx context.Context, action audit.Action, actor access.Principal, outcome audit.Outcome, obj audit.Reference) {
	if h.Audit == nil {
		return
	}
	// Audit write failure must not abort an already committed domain state transition.
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  action,
		Actor:   audit.UUID(actor.AccountID),
		Object:  obj,
		Outcome: outcome,
	})
}

func (h Handlers) isAdminAccount(ctx context.Context, accountID string) bool {
	return h.hasAnyRole(ctx, accountID, "admin", "administrator", "superadmin")
}

func (h Handlers) isModeratorAccount(ctx context.Context, accountID string) bool {
	return h.hasAnyRole(ctx, accountID, "admin", "administrator", "superadmin", "moderator")
}

func (h Handlers) hasAnyRole(ctx context.Context, accountID string, allowed ...string) bool {
	if h.Accounts == nil || accountID == "" {
		return false
	}
	summary, found, err := h.Accounts.ByAccountID(ctx, accountID)
	if err != nil || !found {
		return false
	}
	for _, role := range summary.Roles {
		norm := strings.ToLower(strings.TrimSpace(role))
		if slices.Contains(allowed, norm) {
			return true
		}
	}
	return false
}

func (h Handlers) fetchProfileMap(ctx context.Context, accountIDs []string) map[string]ProfileCard {
	if h.Profiles == nil || len(accountIDs) == 0 {
		return nil
	}
	unique := make([]string, 0, len(accountIDs))
	for _, id := range accountIDs {
		if id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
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

func (h Handlers) filterText(ctx context.Context, text string) (string, bool) {
	dec := contentfilter.Check(ctx, h.ContentFilter, text)
	if dec.Action == contentfilter.ActionReject {
		return "", false
	}
	if dec.Action == contentfilter.ActionMask && dec.Sanitized != "" {
		return dec.Sanitized, true
	}
	return text, true
}

func viewerID(viewer *access.Principal) string {
	if viewer == nil {
		return ""
	}
	return viewer.AccountID
}

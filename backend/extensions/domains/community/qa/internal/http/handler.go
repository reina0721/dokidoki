package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/bounty"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/markdown"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
)

const (
	permQAModerate = "admin.qa.moderate"

	minTitleRunes         = 3
	maxTitleRunes         = 200
	maxTopicsPerQuestion  = 5
	maxTopicRunes         = 40
	maxImagesPerEntity    = 16
	maxImageKeyLen        = 256
	maxInviteMessageRunes = 300
	maxChangeSummaryRunes = 300
	maxCollapseReasonRune = 200
	maxPatchBodyBytes     = 512 * 1024
	defaultImageMaxByte   = 10 * 1024 * 1024
	hardImageMaxByte      = 20 * 1024 * 1024
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type CoinEscrow = ports.CoinEscrow
type NotificationInbox = ports.NotificationInbox
type TopicEnsurer = ports.TopicEnsurer
type TagResolver = ports.TagResolver
type AccountDirectory = ports.AccountDirectory
type ProfileCards = ports.ProfileCards
type InteractionPrivacyReader = ports.InteractionPrivacyReader
type Following = ports.Following
type MutualChecker = ports.MutualChecker
type BlockingRelations = ports.BlockingRelations
type ContentPolicy = ports.ContentPolicy
type PurposeUploadSigner = ports.PurposeUploadSigner

// Handlers binds all HTTP routes owned by domains.qa.
type Handlers struct {
	Store         api.Store
	Markdown      *markdown.Processor
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	ContentFilter contentfilter.Checker
	Escrow        CoinEscrow
	Jobs          jobs.Enqueuer
	Notifications NotificationInbox
	Topics        TopicEnsurer
	Tags          TagResolver
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Privacy       InteractionPrivacyReader
	Following     Following
	Mutual        MutualChecker
	Blocking      BlockingRelations
	ContentPolicy ContentPolicy
	PurposeUpload PurposeUploadSigner
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func (h Handlers) processor() *markdown.Processor {
	if h.Markdown != nil {
		return h.Markdown
	}
	return markdown.New()
}

func (h Handlers) bountyEngine() bounty.Engine {
	return bounty.Engine{
		Store:         h.Store,
		RuntimeCfg:    h.RuntimeCfg,
		Escrow:        h.Escrow,
		Jobs:          h.Jobs,
		Notifications: h.Notifications,
		Clock:         h.Clock,
	}
}

// Register contributes all 20 HTTP endpoints owned by domains.qa.
func (h Handlers) Register(routes transport.Routes) error {
	if h.Markdown == nil {
		h.Markdown = markdown.New()
	}
	for _, rt := range []transport.Route{
		// Question publishing, browsing, supplements & targeted invitations
		{Method: http.MethodPost, Path: "/api/v1/questions/image-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createImageUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/questions", Handle: h.Guard.RequireActiveSession(h.createQuestion)},
		{Method: http.MethodGet, Path: "/api/v1/questions", Handle: h.Guard.Optional(h.listQuestions)},
		{Method: http.MethodGet, Path: "/api/v1/questions/{questionId}", Handle: h.Guard.Optional(h.getQuestion)},
		{Method: http.MethodPatch, Path: "/api/v1/questions/{questionId}", Handle: h.Guard.RequireActiveSession(h.updateQuestion)},
		{Method: http.MethodDelete, Path: "/api/v1/questions/{questionId}", Handle: h.Guard.RequireSession(h.deleteQuestion)},
		{Method: http.MethodPost, Path: "/api/v1/questions/{questionId}/supplements", Handle: h.Guard.RequireActiveSession(h.createSupplement)},
		{Method: http.MethodPost, Path: "/api/v1/questions/{questionId}/invitations", Handle: h.Guard.RequireActiveSession(h.createInvitation)},
		{Method: http.MethodGet, Path: "/api/v1/questions/{questionId}/invitations", Handle: h.Guard.Optional(h.listInvitations)},

		// Bounty escrow acceptance
		{Method: http.MethodPost, Path: "/api/v1/questions/{questionId}/accept-answer", Handle: h.Guard.RequireActiveSession(h.acceptAnswer)},

		// One-question multi-answer service, revisions & voting
		{Method: http.MethodPost, Path: "/api/v1/questions/{questionId}/answers", Handle: h.Guard.RequireActiveSession(h.createAnswer)},
		{Method: http.MethodGet, Path: "/api/v1/questions/{questionId}/answers", Handle: h.Guard.Optional(h.listAnswers)},
		{Method: http.MethodGet, Path: "/api/v1/answers/{answerId}", Handle: h.Guard.Optional(h.getAnswer)},
		{Method: http.MethodPatch, Path: "/api/v1/answers/{answerId}", Handle: h.Guard.RequireActiveSession(h.updateAnswer)},
		{Method: http.MethodDelete, Path: "/api/v1/answers/{answerId}", Handle: h.Guard.RequireSession(h.deleteAnswer)},
		{Method: http.MethodGet, Path: "/api/v1/answers/{answerId}/revisions", Handle: h.Guard.Optional(h.listAnswerRevisions)},
		{Method: http.MethodPut, Path: "/api/v1/answers/{answerId}/vote", Handle: h.Guard.RequireActiveSession(h.voteAnswer)},
		{Method: http.MethodDelete, Path: "/api/v1/answers/{answerId}/vote", Handle: h.Guard.RequireSession(h.unvoteAnswer)},

		// Admin Q&A moderation
		{Method: http.MethodGet, Path: "/api/v1/admin/qa/questions", Permission: permQAModerate, Handle: h.Guard.RequirePermission(permQAModerate, h.adminListQuestions)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/qa/questions/{questionId}", Permission: permQAModerate, Handle: h.Guard.RequirePermission(permQAModerate, h.adminDeleteQuestion)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/qa/answers/{answerId}", Permission: permQAModerate, Handle: h.Guard.RequirePermission(permQAModerate, h.adminDeleteAnswer)},
		{Method: http.MethodPut, Path: "/api/v1/admin/answers/{answerId}/collapse", Permission: permQAModerate, Handle: h.Guard.RequirePermission(permQAModerate, h.adminCollapseAnswer)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/answers/{answerId}/collapse", Permission: permQAModerate, Handle: h.Guard.RequirePermission(permQAModerate, h.adminUncollapseAnswer)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "qa"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "qa.rate_limited", nil)
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
}

func (h Handlers) filterText(ctx context.Context, text string) (string, contentfilter.Action) {
	dec := contentfilter.Check(ctx, h.ContentFilter, text)
	if dec.Action == contentfilter.ActionMask {
		return dec.Sanitized, dec.Action
	}
	return text, dec.Action
}

func (h Handlers) fetchProfileMap(ctx context.Context, accountIDs []string) map[string]ports.ProfileCard {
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

func (h Handlers) fetchTagCards(ctx context.Context, r *http.Request, tagIDs []int64) map[int64]ports.ResolvedTagCard {
	if h.Tags == nil || len(tagIDs) == 0 {
		return nil
	}
	unique := make([]int64, 0, len(tagIDs))
	for _, id := range tagIDs {
		if id > 0 && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil
	}
	cards, err := h.Tags.BatchCardsLocalized(ctx, unique, transport.AcceptedLocales(r.Context()))
	if err != nil {
		return nil
	}
	return cards
}

func (h Handlers) decodeOptionalBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		if r.Body != nil {
			// Empty request bodies carry no JSON payload and can be discarded cleanly.
			_, _ = io.Copy(io.Discard, r.Body)
		}
		return true
	}
	return h.Responder.Decode(w, r, dst)
}

func (h Handlers) decodePatchWithKeys(w http.ResponseWriter, r *http.Request, dst any) (map[string]json.RawMessage, bool) {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxPatchBodyBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxPatchBodyBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return nil, false
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil || keys == nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return nil, false
	}
	cloneReq := r.Clone(r.Context())
	cloneReq.Body = io.NopCloser(bytes.NewReader(raw))
	cloneReq.ContentLength = int64(len(raw))
	if !h.Responder.Decode(w, cloneReq, dst) {
		return nil, false
	}
	return keys, true
}

func (h Handlers) writeMappedError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrQuestionNotFound):
		h.writeErr(w, r, http.StatusNotFound, "qa.question_not_found")
	case errors.Is(err, api.ErrQuestionClosed):
		h.writeErr(w, r, http.StatusConflict, "qa.question_closed")
	case errors.Is(err, api.ErrQuestionAlreadyResolved):
		h.writeErr(w, r, http.StatusConflict, "qa.already_resolved")
	case errors.Is(err, api.ErrQuestionHasHeldBounty):
		h.writeErr(w, r, http.StatusConflict, "qa.question_has_held_bounty")
	case errors.Is(err, api.ErrAnswerNotFound):
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
	case errors.Is(err, api.ErrAnswerAlreadyExists):
		h.writeErr(w, r, http.StatusConflict, "qa.answer_already_exists")
	case errors.Is(err, api.ErrCannotAcceptOwnAnswer):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.cannot_accept_own_answer")
	case errors.Is(err, api.ErrCannotDeleteAccepted):
		h.writeErr(w, r, http.StatusConflict, "qa.cannot_delete_accepted")
	case errors.Is(err, api.ErrInvitationAlreadyExists):
		h.writeErr(w, r, http.StatusConflict, "qa.invitation_already_exists")
	case errors.Is(err, api.ErrInvitationLimitReached):
		h.writeErr(w, r, http.StatusConflict, "qa.invitation_limit_reached")
	case errors.Is(err, api.ErrCannotInviteSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.cannot_invite_self")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "qa.asset_ownership_mismatch")
	case errors.Is(err, api.ErrInsufficientCoins):
		h.writeErr(w, r, http.StatusConflict, "qa.insufficient_coins")
	case errors.Is(err, api.ErrBountyAlreadySettled):
		h.writeErr(w, r, http.StatusConflict, "qa.bounty_already_settled")
	case errors.Is(err, api.ErrEscrowUnavailable):
		h.writeErr(w, r, http.StatusServiceUnavailable, "qa.escrow_unavailable")
	case errors.Is(err, api.ErrInvalidVote), errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "qa.conflict")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "qa.service_unavailable")
	}
}

func (h Handlers) createImageUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in ImageUploadSessionRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	contentType := strings.TrimSpace(in.ContentType)
	if contentType == "" {
		contentType = "image/*"
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	maxBytes := in.MaxBytes
	if maxBytes == 0 {
		maxBytes = defaultImageMaxByte
	}
	if maxBytes < 0 || maxBytes > hardImageMaxByte {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "qa.upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "qa.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, api.PurposeQAImage, contentType, maxBytes)
	if err != nil || grant.AssetKey == "" || grant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "qa.upload_unavailable")
		return
	}
	h.Responder.Created(w, r, ImageUploadGrantDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: formatMillis(grant.ExpiresAt),
		Purpose:   api.PurposeQAImage,
	})
}

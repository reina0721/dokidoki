// Package httpapi implements the HTTP transport handlers for domains.vanity.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/jumppolicy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/locales"
)

const (
	permVanityManage    = "admin.vanity.manage"
	handleCacheName     = "vanity-handles"
	handleCacheEntries  = 4096
	handleCacheTTL      = 60 * time.Second
	millisPerDay        = int64(24 * time.Hour / time.Millisecond)
	maxRequestBodyBytes = 1 << 20
)

var (
	auditVaultCreate   = audit.Define("vanity.vault.create")
	auditVaultDelete   = audit.Define("vanity.vault.delete")
	auditRulesReplace  = audit.Define("vanity.skip_rules.replace")
	auditVoucherIssue       = audit.Define("vanity.voucher.issue")
	auditVoucherRevoke      = audit.Define("vanity.voucher.revoke")
	auditVoucherRedeem      = audit.Define("vanity.voucher.redeem")
	auditHandleUpdate       = audit.Define("vanity.handle.update")
	auditHandleDelete       = audit.Define("vanity.handle.delete")
	auditHandleAdminRelease = audit.Define("vanity.handle.admin_release")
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

// VanityUIDSwapper structurally matches accounts.vanity-uid@1 without importing accounts/api.
type VanityUIDSwapper interface {
	SwapUID(ctx context.Context, accountID string, newUID int64) (oldUID int64, err error)
}

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = domain.ProfileCard

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type uidConflictReason interface {
	error
	UIDConflict() bool
}

type accountAbsentReason interface {
	error
	AccountAbsent() bool
}

type cachedHandleLookup struct {
	found bool
	dto   handleProfileDTO
}

// Handlers binds all HTTP endpoints owned by domains.vanity.
type Handlers struct {
	Store       api.Store
	Reloader    api.PolicyReloader
	Accounts    AccountDirectory
	VanityUID   VanityUIDSwapper
	Profiles    ProfileCards
	RuntimeCfg  runtimecfg.Reader
	HotCache    hotcache.Factory
	Guard       Guard
	Responder   transport.Responder
	Audit       audit.Recorder
	Admission   admission.Policy
	Clock       clock.Source
	handleCache hotcache.Namespace
}

// Register contributes all HTTP endpoints owned by domains.vanity.
func (h Handlers) Register(routes transport.Routes) error {
	if h.HotCache != nil && h.handleCache == nil {
		ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       handleCacheName,
			MaxEntries: handleCacheEntries,
			DefaultTTL: handleCacheTTL,
		})
		if err != nil {
			return err
		}
		h.handleCache = ns
	}

	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/handles/{handle}", Handle: h.Guard.Optional(h.resolveHandle)},
		{Method: http.MethodGet, Path: "/@{handle}", Handle: h.Guard.Optional(h.resolveHandle)},
		{Method: http.MethodGet, Path: "/api/v1/me/handle", Handle: h.Guard.RequireSession(h.getMyHandle)},
		{Method: http.MethodPut, Path: "/api/v1/me/handle", Handle: h.Guard.RequireActiveSession(h.putMyHandle)},
		{Method: http.MethodDelete, Path: "/api/v1/me/handle", Handle: h.Guard.RequireSession(h.deleteMyHandle)},
		{Method: http.MethodGet, Path: "/api/v1/me/vanity/vouchers", Handle: h.Guard.RequireSession(h.listMyVouchers)},
		{Method: http.MethodPost, Path: "/api/v1/me/vanity/vouchers/redeem", Handle: h.Guard.RequireActiveSession(h.redeemVoucher)},
		{Method: http.MethodGet, Path: "/api/v1/admin/vanity/vault", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminListVault)},
		{Method: http.MethodPost, Path: "/api/v1/admin/vanity/vault", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminCreateVaultEntry)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/vanity/vault/{entryId}", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminDeleteVaultEntry)},
		{Method: http.MethodGet, Path: "/api/v1/admin/vanity/skip-rules", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminListSkipRules)},
		{Method: http.MethodPut, Path: "/api/v1/admin/vanity/skip-rules", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminPutSkipRules)},
		{Method: http.MethodGet, Path: "/api/v1/admin/vanity/vouchers", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminListVouchers)},
		{Method: http.MethodPost, Path: "/api/v1/admin/vanity/vouchers", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminIssueVoucher)},
		{Method: http.MethodPost, Path: "/api/v1/admin/vanity/vouchers/{code}/revoke", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminRevokeVoucher)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/vanity/handles/{handle}", Permission: permVanityManage, Handle: h.Guard.RequirePermission(permVanityManage, h.adminReleaseHandle)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "vanity"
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

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) admitWrite(w http.ResponseWriter, r *http.Request, subject string) (func(), bool) {
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(subject))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retrySec, "vanity.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "vanity.invalid_input")
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "vanity.invalid_input")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "vanity.invalid_input")
		return false
	}
	return true
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "vanity.not_found")
	case errors.Is(err, api.ErrReservedHandle):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.handle_reserved")
	case errors.Is(err, api.ErrHandleTaken):
		h.writeErr(w, r, http.StatusConflict, "vanity.handle_taken")
	case errors.Is(err, api.ErrHandleCooldown):
		h.writeErr(w, r, http.StatusTooManyRequests, "vanity.handle_cooldown")
	case errors.Is(err, api.ErrVoucherNotFound):
		h.writeErr(w, r, http.StatusNotFound, "vanity.voucher_not_found")
	case errors.Is(err, api.ErrVoucherExpired):
		h.writeErr(w, r, http.StatusGone, "vanity.voucher_expired")
	case errors.Is(err, api.ErrVoucherAlreadyRedeemed):
		h.writeErr(w, r, http.StatusConflict, "vanity.voucher_already_redeemed")
	case errors.Is(err, api.ErrVoucherRevoked):
		h.writeErr(w, r, http.StatusConflict, "vanity.voucher_revoked")
	case errors.Is(err, api.ErrVaultUnavailable):
		h.writeErr(w, r, http.StatusConflict, "vanity.vault_unavailable")
	case errors.Is(err, api.ErrUIDAlreadyTaken):
		h.writeErr(w, r, http.StatusConflict, "vanity.uid_already_taken")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "vanity.forbidden")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "vanity.conflict")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "vanity.service_unavailable")
	}
}

func (h Handlers) recordAudit(ctx context.Context, action audit.Action, actor access.Principal, outcome audit.Outcome, obj audit.Reference) {
	if h.Audit == nil {
		return
	}
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  action,
		Actor:   audit.UUID(actor.AccountID),
		Object:  obj,
		Outcome: outcome,
	}) // Audit write failure must not abort an already committed domain state transition.
}

func (h Handlers) invalidateHandleCache(keys ...string) {
	if h.handleCache == nil {
		return
	}
	for _, k := range keys {
		if k != "" {
			h.handleCache.Delete(k)
		}
	}
}

func extractHandleParam(r *http.Request) string {
	raw := strings.TrimSpace(r.PathValue("handle"))
	if raw == "" {
		if rest, ok := strings.CutPrefix(r.URL.Path, "/@"); ok {
			raw = strings.TrimSpace(rest)
		} else if rest, ok := strings.CutPrefix(r.URL.Path, "/api/v1/handles/"); ok {
			raw = strings.TrimSpace(rest)
		}
	}
	return strings.TrimPrefix(raw, "@")
}

func (h Handlers) resolveHandle(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	raw := extractHandleParam(r)
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" || len(normalized) > config.MaxHandleLengthCap {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.handle_invalid")
		return
	}

	entry, err := hotcache.GetOrLoad(r.Context(), h.handleCache, normalized, func(loadCtx context.Context) (cachedHandleLookup, error) {
		rec, found, err := h.Store.GetHandleByNormalized(loadCtx, normalized)
		if err != nil {
			return cachedHandleLookup{}, err
		}
		if !found {
			return cachedHandleLookup{found: false}, nil
		}
		uid := rec.UID
		if h.Accounts != nil {
			if acct, ok, acctErr := h.Accounts.ByAccountID(loadCtx, rec.AccountID); acctErr == nil && ok && acct.UID > 0 {
				uid = acct.UID
			}
		}
		dto := handleProfileDTO{
			Handle:           rec.Handle,
			NormalizedHandle: rec.NormalizedHandle,
			UID:              uid,
			CanonicalPath:    canonicalUserPath(uid),
			UpdatedAt:        rec.UpdatedAt,
		}
		if h.Profiles != nil {
			if cards, cardErr := h.Profiles.BatchByAccountIDs(loadCtx, []string{rec.AccountID}); cardErr == nil {
				if card, ok := cards[rec.AccountID]; ok {
					dto.Username = card.Username
					dto.Nickname = card.Nickname
					dto.Avatar = card.Avatar
					dto.Signature = card.Signature
				}
			}
		}
		return cachedHandleLookup{found: true, dto: dto}, nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !entry.found {
		h.writeErr(w, r, http.StatusNotFound, "vanity.not_found")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	h.Responder.OK(w, r, entry.dto)
}

func (h Handlers) getMyHandle(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	rec, found, err := h.Store.GetHandleByAccountID(r.Context(), principal.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.Responder.OK(w, r, myHandleDTO{HasHandle: false, UID: principal.UID})
		return
	}
	h.Responder.OK(w, r, myHandleDTO{
		HasHandle:        true,
		Handle:           rec.Handle,
		NormalizedHandle: rec.NormalizedHandle,
		UID:              rec.UID,
		ShortPath:        "/@" + rec.Handle,
		CreatedAt:        rec.CreatedAt,
		UpdatedAt:        rec.UpdatedAt,
	})
}

func (h Handlers) putMyHandle(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	var req putHandleRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}
	cfg := h.settings(r.Context())
	display, normalized, err := config.ValidateAndNormalizeHandle(req.Handle, cfg)
	if err != nil {
		if errors.Is(err, api.ErrReservedHandle) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.handle_reserved")
			return
		}
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.handle_invalid")
		return
	}

	now := h.nowMillis()
	cooldownMillis := int64(cfg.HandleChangeCooldownDays) * millisPerDay
	rec, prevNorm, err := h.Store.UpsertHandle(r.Context(), principal.AccountID, principal.UID, display, normalized, cooldownMillis, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.invalidateHandleCache(prevNorm, rec.NormalizedHandle)
	h.recordAudit(r.Context(), auditHandleUpdate, principal, audit.Succeeded, audit.Ref("vanity_handle", rec.NormalizedHandle))
	h.Responder.OK(w, r, myHandleDTO{
		HasHandle:        true,
		Handle:           rec.Handle,
		NormalizedHandle: rec.NormalizedHandle,
		UID:              rec.UID,
		ShortPath:        "/@" + rec.Handle,
		CreatedAt:        rec.CreatedAt,
		UpdatedAt:        rec.UpdatedAt,
	})
}

func (h Handlers) deleteMyHandle(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	prevNorm, deleted, err := h.Store.DeleteHandle(r.Context(), principal.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !deleted {
		h.writeErr(w, r, http.StatusNotFound, "vanity.not_found")
		return
	}
	h.invalidateHandleCache(prevNorm)
	h.recordAudit(r.Context(), auditHandleDelete, principal, audit.Succeeded, audit.Ref("vanity_handle", prevNorm))
	h.Responder.NoContent(w, r)
}

func (h Handlers) listMyVouchers(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	vouchers, err := h.Store.ListUserVouchers(r.Context(), principal.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]voucherDTO, 0, len(vouchers))
	for _, v := range vouchers {
		out = append(out, toVoucherDTO(v))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) redeemVoucher(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.VanityUID == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "vanity.uid_swap_unavailable")
		return
	}

	var req redeemVoucherRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}
	code := strings.ToUpper(strings.TrimSpace(req.VoucherCode))
	if code == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}

	now := h.nowMillis()
	reservation, err := h.Store.ReserveVoucherForRedeem(r.Context(), code, principal.AccountID, req.TargetUID, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	oldUID, swapErr := h.VanityUID.SwapUID(r.Context(), principal.AccountID, reservation.TargetUID)
	if swapErr != nil {
		_ = h.Store.RollbackVoucherRedeem(r.Context(), reservation, h.nowMillis()) // Compensate voucher and vault CAS state because UID swap failed.
		var conflict uidConflictReason
		if errors.As(swapErr, &conflict) && conflict.UIDConflict() {
			h.writeErr(w, r, http.StatusConflict, "vanity.uid_already_taken")
			return
		}
		var absent accountAbsentReason
		if errors.As(swapErr, &absent) && absent.AccountAbsent() {
			h.writeErr(w, r, http.StatusNotFound, "vanity.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "vanity.service_unavailable")
		return
	}

	finalized, err := h.Store.FinalizeVoucherRedeem(r.Context(), reservation, principal.AccountID, oldUID, reservation.TargetUID, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	if norm, hErr := h.Store.UpdateHandleUID(r.Context(), principal.AccountID, reservation.TargetUID, now); hErr == nil && norm != "" {
		h.invalidateHandleCache(norm)
	}
	if h.Reloader != nil {
		_ = h.Reloader.Reload(r.Context()) // Refresh jump snapshot best-effort; claimed UID is already persisted in vault.
	}

	h.recordAudit(r.Context(), auditVoucherRedeem, principal, audit.Succeeded, audit.Ref("vanity_voucher", finalized.VoucherID))
	h.Responder.OK(w, r, redeemVoucherReply{
		Voucher:     toVoucherDTO(finalized),
		PreviousUID: oldUID,
		NewUID:      reservation.TargetUID,
	})
}

func (h Handlers) adminListVault(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	q := r.URL.Query()
	filter := api.VaultFilter{
		Kind:     strings.TrimSpace(q.Get("kind")),
		Status:   strings.TrimSpace(q.Get("status")),
		Tier:     strings.TrimSpace(q.Get("tier")),
		Page:     parsePositiveInt(q.Get("page"), 1),
		PageSize: parsePositiveInt(q.Get("pageSize"), 20),
	}
	if filter.Kind != "" && !api.ValidKind(filter.Kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}
	if filter.Status != "" && !api.ValidVaultStatus(filter.Status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}
	if filter.Tier != "" && !api.ValidTier(filter.Tier) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}

	items, total, err := h.Store.ListVault(r.Context(), filter)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]vaultEntryDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toVaultEntryDTO(it))
	}
	page := filter.Page
	pageSize := filter.PageSize
	if pageSize > 100 {
		pageSize = 100
	}
	h.Responder.OK(w, r, out, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			HasMore:  int64(page*pageSize) < total,
		},
	})
}

func (h Handlers) adminCreateVaultEntry(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	var req createVaultEntryRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = api.KindUID
	}
	created, err := h.Store.CreateVaultEntry(r.Context(), api.CreateVaultEntryInput{
		Kind:      kind,
		Number:    req.Number,
		Status:    strings.TrimSpace(req.Status),
		Tier:      strings.TrimSpace(req.Tier),
		Note:      strings.TrimSpace(req.Note),
		CreatedBy: principal.AccountID,
		Now:       h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if h.Reloader != nil {
		_ = h.Reloader.Reload(r.Context()) // Refresh jump snapshot best-effort; vault entry is durably persisted.
	}
	h.recordAudit(r.Context(), auditVaultCreate, principal, audit.Succeeded,
		audit.Ref("vanity_vault", created.EntryID),
	)
	h.Responder.Created(w, r, toVaultEntryDTO(created))
}

func (h Handlers) adminDeleteVaultEntry(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	entryID := strings.TrimSpace(r.PathValue("entryId"))
	if entryID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}
	deleted, err := h.Store.DeleteVaultEntry(r.Context(), entryID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if h.Reloader != nil {
		_ = h.Reloader.Reload(r.Context()) // Refresh jump snapshot best-effort after vault deletion.
	}
	h.recordAudit(r.Context(), auditVaultDelete, principal, audit.Succeeded,
		audit.Ref("vanity_vault", deleted.EntryID),
	)
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminListSkipRules(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind != "" && !api.ValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}
	rules, err := h.Store.ListSkipRules(r.Context(), kind)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]skipRuleDTO, 0, len(rules))
	for _, rule := range rules {
		out = append(out, toSkipRuleDTO(rule))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminPutSkipRules(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	var req putSkipRulesRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = api.KindUID
	}
	if !api.ValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}
	domainRules := make([]api.SkipRule, 0, len(req.Rules))
	for _, rDTO := range req.Rules {
		domainRules = append(domainRules, api.SkipRule{
			RuleID:      strings.TrimSpace(rDTO.RuleID),
			Kind:        kind,
			PatternType: strings.TrimSpace(rDTO.PatternType),
			Start:       rDTO.Start,
			End:         rDTO.End,
			Suffix:      strings.TrimSpace(rDTO.Suffix),
			MinDigits:   rDTO.MinDigits,
			Numbers:     rDTO.Numbers,
			Enabled:     rDTO.Enabled,
			Note:        strings.TrimSpace(rDTO.Note),
		})
	}
	if err := jumppolicy.ValidateRules(domainRules); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	saved, err := h.Store.ReplaceSkipRules(r.Context(), kind, domainRules, principal.AccountID, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if h.Reloader != nil {
		if err := h.Reloader.UpdateRules(r.Context(), kind, saved); err != nil {
			h.writeStoreErr(w, r, err)
			return
		}
	}
	h.recordAudit(r.Context(), auditRulesReplace, principal, audit.Succeeded,
		audit.Ref("vanity_skip_rules", kind),
	)
	out := make([]skipRuleDTO, 0, len(saved))
	for _, rule := range saved {
		out = append(out, toSkipRuleDTO(rule))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminIssueVoucher(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	var req issueVoucherRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}
	now := h.nowMillis()
	cfg := h.settings(r.Context())

	ownerAccountID := strings.TrimSpace(req.OwnerAccountID)
	if ownerAccountID == "" && req.OwnerUID != nil && *req.OwnerUID > 0 {
		if h.Accounts == nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
			return
		}
		acct, found, err := h.Accounts.ByUID(r.Context(), *req.OwnerUID)
		if err != nil {
			h.writeStoreErr(w, r, err)
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "vanity.not_found")
			return
		}
		ownerAccountID = acct.AccountID
	}

	var expiresAt *int64
	if req.ExpiresAt != nil {
		if *req.ExpiresAt <= now {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
			return
		}
		v := *req.ExpiresAt
		expiresAt = &v
	} else {
		days := cfg.VoucherDefaultExpiryDays
		if req.ExpiresInDays != nil {
			if *req.ExpiresInDays < 1 || *req.ExpiresInDays > config.MaxVoucherExpiryDays {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
				return
			}
			days = *req.ExpiresInDays
		}
		v := now + int64(days)*millisPerDay
		expiresAt = &v
	}

	voucher, err := h.Store.IssueVoucher(r.Context(), api.IssueVoucherInput{
		VoucherCode:    strings.TrimSpace(req.VoucherCode),
		TargetUID:      req.TargetUID,
		AllowedTiers:   req.AllowedTiers,
		OwnerAccountID: ownerAccountID,
		Note:           strings.TrimSpace(req.Note),
		IssuedBy:       principal.AccountID,
		ExpiresAt:      expiresAt,
		Now:            now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditVoucherIssue, principal, audit.Succeeded,
		audit.Ref("vanity_voucher", voucher.VoucherID),
	)
	h.Responder.Created(w, r, toVoucherDTO(voucher))
}

func (h Handlers) adminListVouchers(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	q := r.URL.Query()
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	switch status {
	case "", "all", api.VoucherStatusActive, api.VoucherStatusRedeemed, api.VoucherStatusRevoked:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}
	filter := api.VoucherFilter{
		Status:   status,
		Query:    strings.TrimSpace(q.Get("q")),
		Page:     parsePositiveInt(q.Get("page"), 1),
		PageSize: parsePositiveInt(q.Get("pageSize"), 20),
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	vouchers, total, err := h.Store.ListAdminVouchers(r.Context(), filter)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]voucherDTO, 0, len(vouchers))
	for _, v := range vouchers {
		out = append(out, toVoucherDTO(v))
	}
	h.Responder.OK(w, r, out, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     filter.Page,
			PageSize: filter.PageSize,
			Total:    total,
			HasMore:  int64(filter.Page*filter.PageSize) < total,
		},
	})
}

func (h Handlers) adminRevokeVoucher(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	code := strings.TrimSpace(r.PathValue("code"))
	if code == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.invalid_input")
		return
	}
	revoked, err := h.Store.RevokeVoucher(r.Context(), code, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditVoucherRevoke, principal, audit.Succeeded, audit.Ref("vanity_voucher", revoked.VoucherID))
	h.Responder.OK(w, r, toVoucherDTO(revoked))
}

func (h Handlers) adminReleaseHandle(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	raw := extractHandleParam(r)
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" || len(normalized) > config.MaxHandleLengthCap {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "vanity.handle_invalid")
		return
	}
	rec, found, err := h.Store.AdminReleaseHandle(r.Context(), normalized)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "vanity.not_found")
		return
	}
	h.invalidateHandleCache(rec.NormalizedHandle)
	h.recordAudit(r.Context(), auditHandleAdminRelease, principal, audit.Succeeded, audit.Ref("vanity_handle", rec.NormalizedHandle))
	h.Responder.NoContent(w, r)
}

func parsePositiveInt(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < 1 {
		return fallback
	}
	return v
}

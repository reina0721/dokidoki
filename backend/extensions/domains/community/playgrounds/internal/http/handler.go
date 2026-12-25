// Package httpapi implements the HTTP transport handlers for domains.playgrounds.
package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/raffle"
)

const (
	permPlaygroundsManage = "admin.playgrounds.manage"
	festivalCacheName     = "playgrounds-festival-theme"
	festivalCacheKey      = "active-themes"
	festivalCacheEntries  = 16
	millisPerDay          = int64(24 * time.Hour / time.Millisecond)
	maxRequestBodyBytes   = 2 << 20
)

var (
	auditAchievementCreate = audit.Define("playgrounds.achievement.create")
	auditAchievementUpdate = audit.Define("playgrounds.achievement.update")
	auditAchievementDelete = audit.Define("playgrounds.achievement.delete")
	auditAchievementGrant  = audit.Define("playgrounds.achievement.grant")
	auditRaffleDraw        = audit.Define("playgrounds.raffle.draw")
	auditThemeCreate       = audit.Define("playgrounds.festival_theme.create")
	auditThemeUpdate       = audit.Define("playgrounds.festival_theme.update")
	auditThemeDelete       = audit.Define("playgrounds.festival_theme.delete")
	auditAirdropCreate     = audit.Define("playgrounds.airdrop.create")
	auditAirdropUpdate     = audit.Define("playgrounds.airdrop.update")
	auditAirdropDelete     = audit.Define("playgrounds.airdrop.delete")
	auditAirdropClaim      = audit.Define("playgrounds.airdrop.claim")
	auditCapsuleDelete     = audit.Define("playgrounds.time_capsule.delete")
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

// AccountUIDOriginReader is an optional extension interface implemented by
// accounts.directory@1 providers to expose an account's immutable pre-swap birth UID.
type AccountUIDOriginReader interface {
	FoundingUID(ctx context.Context, accountID string) (originalUID int64, swapped bool, found bool, err error)
}

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = domain.ProfileCard

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// FloorCandidateReader optionally supplies comment floor entries for raffle draws.
type FloorCandidateReader interface {
	ListFloors(ctx context.Context, targetType, targetRef string) ([]api.FloorCandidate, error)
}

// Handlers binds all HTTP endpoints owned by domains.playgrounds.
type Handlers struct {
	Store         api.Store
	Accounts      AccountDirectory
	Profiles      ProfileCards
	FloorReader   FloorCandidateReader
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	festivalCache hotcache.Namespace
}

// Register contributes all HTTP endpoints owned by domains.playgrounds.
func (h Handlers) Register(routes transport.Routes) error {
	if h.HotCache != nil && h.festivalCache == nil {
		ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       festivalCacheName,
			MaxEntries: festivalCacheEntries,
			DefaultTTL: time.Duration(config.DefaultFestivalCacheTTLSeconds) * time.Second,
		})
		if err != nil {
			return err
		}
		h.festivalCache = ns
	}

	for _, rt := range []transport.Route{
		// 1. Achievements & Global-Sequence Certificates
		{Method: http.MethodGet, Path: "/api/v1/achievements", Handle: h.Guard.Optional(h.listAchievements)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/achievements", Handle: h.Guard.Optional(h.listUserAchievements)},
		{Method: http.MethodPost, Path: "/api/v1/me/achievements/{achievementId}/claim", Handle: h.Guard.RequireActiveSession(h.claimAchievement)},
		{Method: http.MethodGet, Path: "/api/v1/admin/achievements", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminListAchievements)},
		{Method: http.MethodPost, Path: "/api/v1/admin/achievements", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminCreateAchievement)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/achievements/{achievementId}", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminPatchAchievement)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/achievements/{achievementId}", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminDeleteAchievement)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/achievements/{achievementId}/grant", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminGrantAchievement)},

		// 2. Comment Floor Raffles
		{Method: http.MethodPost, Path: "/api/v1/raffles", Handle: h.Guard.RequireActiveSession(h.createRaffle)},
		{Method: http.MethodGet, Path: "/api/v1/raffles/{raffleId}", Handle: h.Guard.Optional(h.getRaffle)},
		{Method: http.MethodPost, Path: "/api/v1/raffles/{raffleId}/draw", Handle: h.Guard.RequireActiveSession(h.drawRaffle)},
		{Method: http.MethodGet, Path: "/api/v1/admin/raffles", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminListRaffles)},

		// 3. Festival Themes
		{Method: http.MethodGet, Path: "/api/v1/site/festival-theme", Handle: h.Guard.Optional(h.getActiveFestivalTheme)},
		{Method: http.MethodGet, Path: "/api/v1/admin/site/festival-themes", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminListFestivalThemes)},
		{Method: http.MethodPost, Path: "/api/v1/admin/site/festival-themes", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminCreateFestivalTheme)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/site/festival-themes/{themeId}", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminPatchFestivalTheme)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/site/festival-themes/{themeId}", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminDeleteFestivalTheme)},

		// 4. Passphrase Airdrops
		{Method: http.MethodPost, Path: "/api/v1/airdrops/claim", Handle: h.Guard.RequireActiveSession(h.claimAirdrop)},
		{Method: http.MethodGet, Path: "/api/v1/admin/airdrops", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminListAirdrops)},
		{Method: http.MethodPost, Path: "/api/v1/admin/airdrops", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminCreateAirdrop)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/airdrops/{airdropId}", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminPatchAirdrop)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/airdrops/{airdropId}", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminDeleteAirdrop)},

		// 5. Scheduled Time Capsules
		{Method: http.MethodPost, Path: "/api/v1/time-capsules", Handle: h.Guard.RequireActiveSession(h.createTimeCapsule)},
		{Method: http.MethodGet, Path: "/api/v1/me/time-capsules", Handle: h.Guard.RequireSession(h.listMyTimeCapsules)},
		{Method: http.MethodGet, Path: "/api/v1/time-capsules/{capsuleId}", Handle: h.Guard.Optional(h.getTimeCapsule)},
		{Method: http.MethodGet, Path: "/api/v1/admin/time-capsules", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminListTimeCapsules)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/time-capsules/{capsuleId}", Permission: permPlaygroundsManage, Handle: h.Guard.RequirePermission(permPlaygroundsManage, h.adminDeleteTimeCapsule)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "playgrounds"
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
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retrySec, "playgrounds.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) decodeRequiredJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "playgrounds.invalid_input")
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "playgrounds.invalid_input")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "playgrounds.invalid_input")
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
		h.writeErr(w, r, http.StatusBadRequest, "playgrounds.invalid_input")
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return true
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "playgrounds.invalid_input")
		return false
	}
	return true
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
	case errors.Is(err, api.ErrAlreadyUnlocked):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.achievement_already_unlocked")
	case errors.Is(err, api.ErrCriteriaNotMet):
		h.writeErr(w, r, http.StatusForbidden, "playgrounds.achievement_criteria_not_met")
	case errors.Is(err, api.ErrSupplyExhausted):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.achievement_supply_exhausted")
	case errors.Is(err, api.ErrDisabled):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.achievement_disabled")
	case errors.Is(err, api.ErrAlreadyDrawn):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.raffle_already_drawn")
	case errors.Is(err, api.ErrNoEligibleEntries):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.raffle_no_eligible_entries")
	case errors.Is(err, api.ErrDrawNotReady):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.raffle_draw_not_ready")
	case errors.Is(err, api.ErrAirdropNotFound):
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.airdrop_not_found")
	case errors.Is(err, api.ErrAirdropInactive):
		h.writeErr(w, r, http.StatusGone, "playgrounds.airdrop_inactive")
	case errors.Is(err, api.ErrAlreadyClaimed):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.airdrop_already_claimed")
	case errors.Is(err, api.ErrQuotaExhausted):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.airdrop_quota_exhausted")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "playgrounds.forbidden")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "playgrounds.conflict")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "playgrounds.service_unavailable")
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

func (h Handlers) invalidateFestivalCache() {
	if h.festivalCache != nil {
		h.festivalCache.Purge()
	}
}

// --- 1. Achievements & Global-Sequence Certificate Wall ---

func (h Handlers) listAchievements(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	defs, err := h.Store.ListAchievements(r.Context(), false)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var totalUnlocks int64
	for _, d := range defs {
		totalUnlocks += d.UnlockCount
	}
	out := make([]achievementCatalogDTO, 0, len(defs))
	for _, d := range defs {
		out = append(out, toAchievementCatalogDTO(d, totalUnlocks))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) listUserAchievements(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid < 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}

	var unlocks []api.AchievementUnlock
	if h.Accounts != nil {
		acct, found, acctErr := h.Accounts.ByUID(r.Context(), uid)
		if acctErr != nil {
			h.writeStoreErr(w, r, acctErr)
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
			return
		}
		unlocks, err = h.Store.ListUserAchievements(r.Context(), acct.AccountID)
	} else {
		unlocks, err = h.Store.ListUserAchievementsByUID(r.Context(), uid)
	}
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	defs, err := h.Store.ListAchievements(r.Context(), true)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	defMap := make(map[string]*api.AchievementDefinition, len(defs))
	for i := range defs {
		defMap[defs[i].AchievementID] = &defs[i]
	}

	out := make([]achievementUnlockDTO, 0, len(unlocks))
	for _, u := range unlocks {
		out = append(out, toAchievementUnlockDTO(u, defMap[u.AchievementID]))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) claimAchievement(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	achID := strings.TrimSpace(r.PathValue("achievementId"))
	if achID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	var req claimAchievementRequest
	if !h.decodeOptionalJSON(w, r, &req) {
		return
	}

	def, found, err := h.Store.GetAchievement(r.Context(), achID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
		return
	}
	if !def.Enabled {
		h.writeErr(w, r, http.StatusConflict, "playgrounds.achievement_disabled")
		return
	}

	now := h.nowMillis()
	if !h.satisfiesCriteria(r.Context(), def, principal, req.ClaimCode, now) {
		h.writeErr(w, r, http.StatusForbidden, "playgrounds.achievement_criteria_not_met")
		return
	}

	unlock, err := h.Store.UnlockAchievement(r.Context(), def.AchievementID, principal.AccountID, principal.UID, "", "", now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toAchievementUnlockDTO(unlock, &def))
}

func (h Handlers) satisfiesCriteria(ctx context.Context, def api.AchievementDefinition, principal access.Principal, claimCode string, now int64) bool {
	switch def.CriteriaType {
	case api.CriteriaOpen:
		return true
	case api.CriteriaManual:
		return false
	case api.CriteriaUIDRange:
		return h.satisfiesUIDRangeCriteria(ctx, def, principal, now)
	case api.CriteriaClaimCode:
		provided := api.HashPassphrase(claimCode)
		if provided == "" || def.ClaimCodeHash == "" {
			return false
		}
		return subtle.ConstantTimeCompare([]byte(provided), []byte(def.ClaimCodeHash)) == 1
	case api.CriteriaAccountAgeDays:
		if def.MinAccountAgeDays <= 0 {
			return true
		}
		if h.Accounts == nil {
			return false
		}
		acct, ok, err := h.Accounts.ByAccountID(ctx, principal.AccountID)
		if err != nil || !ok || acct.CreatedAt <= 0 {
			return false
		}
		return now-acct.CreatedAt >= int64(def.MinAccountAgeDays)*millisPerDay
	default:
		return false
	}
}

func (h Handlers) satisfiesUIDRangeCriteria(ctx context.Context, def api.AchievementDefinition, principal access.Principal, now int64) bool {
	if def.MaxUID <= 0 {
		return false
	}
	effectiveUID := principal.UID
	if h.Accounts != nil {
		acct, ok, err := h.Accounts.ByAccountID(ctx, principal.AccountID)
		if err != nil || !ok {
			return false
		}
		effectiveUID = acct.UID
		if def.MinAccountAgeDays > 0 {
			if acct.CreatedAt <= 0 || now-acct.CreatedAt < int64(def.MinAccountAgeDays)*millisPerDay {
				return false
			}
		}
		if originReader, ok := h.Accounts.(AccountUIDOriginReader); ok {
			origUID, swapped, found, oErr := originReader.FoundingUID(ctx, principal.AccountID)
			if oErr != nil || !found {
				return false
			}
			if swapped && origUID <= 0 {
				return false
			}
			if origUID > 0 {
				effectiveUID = origUID
			}
		} else if acct.CreatedAt > 0 {
			// Sequential UIDs are allocated monotonically in time: an account registered after
			// UID (MaxUID + 1) already existed can only hold UID <= MaxUID via a later vanity UID swap.
			if boundary, found, bErr := h.Accounts.ByUID(ctx, def.MaxUID+1); bErr == nil && found && boundary.CreatedAt > 0 && acct.CreatedAt > boundary.CreatedAt {
				return false
			}
		}
	}
	return effectiveUID > 0 && effectiveUID <= def.MaxUID
}

func (h Handlers) adminListAchievements(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	defs, err := h.Store.ListAchievements(r.Context(), true)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var totalUnlocks int64
	for _, d := range defs {
		totalUnlocks += d.UnlockCount
	}
	out := make([]achievementCatalogDTO, 0, len(defs))
	for _, d := range defs {
		out = append(out, toAchievementCatalogDTO(d, totalUnlocks))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminCreateAchievement(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	var req createAchievementRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	criteria := strings.TrimSpace(req.CriteriaType)
	if criteria == "" {
		criteria = api.CriteriaOpen
	}
	created, err := h.Store.CreateAchievement(r.Context(), api.CreateAchievementInput{
		AchievementID:     strings.TrimSpace(req.AchievementID),
		Title:             strings.TrimSpace(req.Title),
		Description:       strings.TrimSpace(req.Description),
		ClueText:          strings.TrimSpace(req.ClueText),
		IconKey:           strings.TrimSpace(req.IconKey),
		Category:          strings.TrimSpace(req.Category),
		CertPrefix:        strings.TrimSpace(req.CertPrefix),
		CriteriaType:      criteria,
		MinAccountAgeDays: req.MinAccountAgeDays,
		MaxUID:            req.MaxUID,
		ClaimCode:         req.ClaimCode,
		MaxSupply:         req.MaxSupply,
		Hidden:            req.Hidden,
		Enabled:           enabled,
		SortOrder:         req.SortOrder,
		ActorAccountID:    principal.AccountID,
		Now:               h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAchievementCreate, principal, audit.Succeeded, audit.Ref("achievement", created.AchievementID))
	h.Responder.Created(w, r, toAchievementCatalogDTO(created, created.UnlockCount))
}

func (h Handlers) adminPatchAchievement(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	achID := strings.TrimSpace(r.PathValue("achievementId"))
	if achID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	var req patchAchievementRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	updated, err := h.Store.PatchAchievement(r.Context(), achID, api.PatchAchievementInput{
		Title:             req.Title,
		Description:       req.Description,
		ClueText:          req.ClueText,
		IconKey:           req.IconKey,
		Category:          req.Category,
		CertPrefix:        req.CertPrefix,
		CriteriaType:      req.CriteriaType,
		MinAccountAgeDays: req.MinAccountAgeDays,
		MaxUID:            req.MaxUID,
		ClaimCode:         req.ClaimCode,
		MaxSupply:         req.MaxSupply,
		Hidden:            req.Hidden,
		Enabled:           req.Enabled,
		SortOrder:         req.SortOrder,
		Now:               h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAchievementUpdate, principal, audit.Succeeded, audit.Ref("achievement", updated.AchievementID))
	h.Responder.OK(w, r, toAchievementCatalogDTO(updated, updated.UnlockCount))
}

func (h Handlers) adminDeleteAchievement(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	achID := strings.TrimSpace(r.PathValue("achievementId"))
	if achID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	if err := h.Store.DeleteAchievement(r.Context(), achID); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAchievementDelete, principal, audit.Succeeded, audit.Ref("achievement", achID))
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminGrantAchievement(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid < 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	achID := strings.TrimSpace(r.PathValue("achievementId"))
	if achID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	var req grantAchievementRequest
	if !h.decodeOptionalJSON(w, r, &req) {
		return
	}

	targetAccountID := strings.TrimSpace(req.AccountID)
	if h.Accounts != nil {
		acct, found, acctErr := h.Accounts.ByUID(r.Context(), uid)
		if acctErr != nil {
			h.writeStoreErr(w, r, acctErr)
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
			return
		}
		targetAccountID = acct.AccountID
	}
	if targetAccountID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}

	def, found, err := h.Store.GetAchievement(r.Context(), achID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
		return
	}

	unlock, err := h.Store.UnlockAchievement(r.Context(), def.AchievementID, targetAccountID, uid, principal.AccountID, req.Reason, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAchievementGrant, principal, audit.Succeeded, audit.Ref("achievement_unlock", unlock.UnlockID))
	h.Responder.Created(w, r, toAchievementUnlockDTO(unlock, &def))
}

// --- 2. Comment Floor Raffle Engine ---

func (h Handlers) createRaffle(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	var req createRaffleRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	cfg := h.settings(r.Context())
	if req.WinnerCount < 1 || req.WinnerCount > cfg.RaffleMaxWinners {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	dedupe := true
	if req.DedupeByAccount != nil {
		dedupe = *req.DedupeByAccount
	}
	now := h.nowMillis()
	drawAt := req.DrawAt
	if drawAt <= 0 {
		drawAt = now
	}
	created, err := h.Store.CreateRaffle(r.Context(), api.CreateRaffleInput{
		CreatorAccountID:  principal.AccountID,
		CreatorUID:        principal.UID,
		TargetType:        strings.TrimSpace(req.TargetType),
		TargetRef:         strings.TrimSpace(req.TargetRef),
		Title:             strings.TrimSpace(req.Title),
		Description:       strings.TrimSpace(req.Description),
		DrawMode:          strings.TrimSpace(req.DrawMode),
		TailNumbers:       req.TailNumbers,
		WinnerCount:       req.WinnerCount,
		DrawAt:            drawAt,
		MinAccountAgeDays: req.MinAccountAgeDays,
		MinLevel:          req.MinLevel,
		DedupeByAccount:   dedupe,
		PublicSeed:        strings.TrimSpace(req.PublicSeed),
		Now:               now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toFloorRaffleDTO(created, nil))
}

func (h Handlers) getRaffle(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	raffleID := strings.TrimSpace(r.PathValue("raffleId"))
	if raffleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	item, outcome, found, err := h.Store.GetRaffle(r.Context(), raffleID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
		return
	}
	h.Responder.OK(w, r, toFloorRaffleDTO(item, outcome))
}

func (h Handlers) drawRaffle(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	raffleID := strings.TrimSpace(r.PathValue("raffleId"))
	if raffleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	var req drawRaffleRequest
	if !h.decodeOptionalJSON(w, r, &req) {
		return
	}

	item, existingOutcome, found, err := h.Store.GetRaffle(r.Context(), raffleID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
		return
	}
	if item.CreatorAccountID != principal.AccountID && !h.isAdminAccount(r.Context(), principal.AccountID) {
		h.writeErr(w, r, http.StatusForbidden, "playgrounds.forbidden")
		return
	}
	if item.Status == api.RaffleStatusDrawn || existingOutcome != nil {
		h.writeErr(w, r, http.StatusConflict, "playgrounds.raffle_already_drawn")
		return
	}

	now := h.nowMillis()
	if item.DrawAt > now {
		h.writeErr(w, r, http.StatusConflict, "playgrounds.raffle_draw_not_ready")
		return
	}

	var candidates []api.FloorCandidate
	if len(req.Entries) > 0 {
		candidates = make([]api.FloorCandidate, 0, len(req.Entries))
		for _, e := range req.Entries {
			candidates = append(candidates, api.FloorCandidate{
				Floor:            e.Floor,
				CommentID:        strings.TrimSpace(e.CommentID),
				AccountID:        strings.TrimSpace(e.AccountID),
				UID:              e.UID,
				AccountCreatedAt: e.AccountCreatedAt,
				UserLevel:        e.UserLevel,
				Deleted:          e.Deleted,
			})
		}
	} else if h.FloorReader != nil {
		candidates, err = h.FloorReader.ListFloors(r.Context(), item.TargetType, item.TargetRef)
		if err != nil {
			h.writeStoreErr(w, r, err)
			return
		}
	}

	// Hydrate authoritative account creation timestamps from accounts.directory@1 when wired.
	if h.Accounts != nil && len(candidates) > 0 {
		accountIDs := make([]string, 0, len(candidates))
		seen := make(map[string]bool, len(candidates))
		for _, c := range candidates {
			if c.AccountID != "" && !seen[c.AccountID] {
				seen[c.AccountID] = true
				accountIDs = append(accountIDs, c.AccountID)
			}
		}
		if summaries, acctErr := h.Accounts.BatchByAccountIDs(r.Context(), accountIDs); acctErr == nil {
			for i := range candidates {
				if summary, ok := summaries[candidates[i].AccountID]; ok {
					if summary.CreatedAt > 0 {
						candidates[i].AccountCreatedAt = summary.CreatedAt
					}
					if summary.UID > 0 {
						candidates[i].UID = summary.UID
					}
				}
			}
		}
	}

	cfg := h.settings(r.Context())
	outcome, err := raffle.Evaluate(item, candidates, cfg.RaffleMinAccountAgeDays, cfg.RaffleMinLevel, principal.AccountID, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	saved, err := h.Store.SaveRaffleOutcome(r.Context(), outcome)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	item.Status = api.RaffleStatusDrawn
	item.DrawnAt = &saved.DrawnAt
	h.recordAudit(r.Context(), auditRaffleDraw, principal, audit.Succeeded, audit.Ref("floor_raffle", item.RaffleID))
	h.Responder.OK(w, r, toFloorRaffleDTO(item, &saved))
}

func (h Handlers) adminListRaffles(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	switch status {
	case "", "all", api.RaffleStatusOpen, api.RaffleStatusDrawn, api.RaffleStatusCanceled:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	items, outcomes, total, err := h.Store.ListRaffles(r.Context(), status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]floorRaffleDTO, 0, len(items))
	for _, it := range items {
		var oc *api.FloorRaffleOutcome
		if found, ok := outcomes[it.RaffleID]; ok {
			cp := found
			oc = &cp
		}
		out = append(out, toFloorRaffleDTO(it, oc))
	}
	h.Responder.OK(w, r, out, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) isAdminAccount(ctx context.Context, accountID string) bool {
	if h.Accounts == nil || accountID == "" {
		return false
	}
	summary, found, err := h.Accounts.ByAccountID(ctx, accountID)
	if err != nil || !found {
		return false
	}
	for _, role := range summary.Roles {
		switch strings.ToLower(strings.TrimSpace(role)) {
		case "admin", "administrator", "superadmin":
			return true
		}
	}
	return false
}

// --- 3. Festival Themes (hotcache + ETag/304 + Kill-Switch) ---

func hasFestivalAuthHeaders(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.TrimSpace(r.Header.Get("Cookie")) != "" || strings.TrimSpace(r.Header.Get("Authorization")) != ""
}

func (h Handlers) getActiveFestivalTheme(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.settings(r.Context())
	ttlSeconds := cfg.FestivalCacheTTLSeconds
	transport.MergeVary(w.Header(), "Cookie", "Authorization")
	credentialed := principal != nil || hasFestivalAuthHeaders(r)

	if cfg.FestivalKillSwitch {
		etag := `"festival:killswitch"`
		w.Header().Set("ETag", etag)
		if credentialed {
			w.Header().Set("Cache-Control", "private, no-store")
		} else {
			w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", ttlSeconds))
		}
		if ifNoneMatchSatisfied(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		h.Responder.OK(w, r, activeFestivalThemeReply{Active: false, KillSwitched: true})
		return
	}

	now := h.nowMillis()
	themes, err := hotcache.GetOrLoadWithTTL(r.Context(), h.festivalCache, festivalCacheKey, func(loadCtx context.Context) ([]api.FestivalTheme, time.Duration, error) {
		list, loadErr := h.Store.FindActiveFestivalThemes(loadCtx, now)
		if loadErr != nil {
			return nil, -1, loadErr
		}
		return list, time.Duration(ttlSeconds) * time.Second, nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	var viewerUID int64
	if principal != nil {
		viewerUID = principal.UID
	}

	var hasActivePreview bool
	for i := range themes {
		t := themes[i]
		if t.Enabled && !t.KillSwitch && now >= t.StartAt && now < t.EndAt && t.PreviewOnly {
			hasActivePreview = true
			break
		}
	}

	var chosen *api.FestivalTheme
	for i := range themes {
		t := themes[i]
		// Re-check time window on cache hit so expired themes deactivate promptly.
		if !t.Enabled || t.KillSwitch || now < t.StartAt || now >= t.EndAt {
			continue
		}
		if t.PreviewOnly {
			if viewerUID == 0 || !slices.Contains(t.PreviewAllowUIDs, viewerUID) {
				continue
			}
		}
		chosen = &t
		break
	}

	privateCache := hasActivePreview || credentialed
	if chosen == nil {
		etag := `"festival:none"`
		w.Header().Set("ETag", etag)
		if privateCache {
			w.Header().Set("Cache-Control", "private, no-store")
		} else {
			w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", ttlSeconds))
		}
		if ifNoneMatchSatisfied(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		h.Responder.OK(w, r, activeFestivalThemeReply{Active: false})
		return
	}

	dto := toFestivalThemeDTO(*chosen)
	etag := festivalThemeETag(*chosen)
	w.Header().Set("ETag", etag)
	if privateCache || chosen.PreviewOnly {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", ttlSeconds))
	}
	if ifNoneMatchSatisfied(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Responder.OK(w, r, activeFestivalThemeReply{Active: true, Theme: &dto})
}

func festivalThemeETag(t api.FestivalTheme) string {
	raw := fmt.Sprintf("%s:%d:%d:%v:%v", t.ThemeID, t.Version, t.UpdatedAt, t.PreviewOnly, t.KillSwitch)
	sum := sha256.Sum256([]byte(raw))
	return `"festival:` + hex.EncodeToString(sum[:8]) + `"`
}

func ifNoneMatchSatisfied(headerVal, etag string) bool {
	if headerVal == "" || etag == "" {
		return false
	}
	for part := range strings.SplitSeq(headerVal, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "*" || candidate == etag || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}

func (h Handlers) adminListFestivalThemes(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	items, err := h.Store.ListFestivalThemes(r.Context())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]festivalThemeDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toFestivalThemeDTO(it))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminCreateFestivalTheme(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	var req createFestivalThemeRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	created, err := h.Store.CreateFestivalTheme(r.Context(), api.CreateFestivalThemeInput{
		ThemeID:          strings.TrimSpace(req.ThemeID),
		Name:             strings.TrimSpace(req.Name),
		Description:      strings.TrimSpace(req.Description),
		LogoURL:          strings.TrimSpace(req.LogoURL),
		ParticlePreset:   strings.TrimSpace(req.ParticlePreset),
		ProgressIconURL:  strings.TrimSpace(req.ProgressIconURL),
		SkinKey:          strings.TrimSpace(req.SkinKey),
		AccentColor:      strings.TrimSpace(req.AccentColor),
		BannerText:       strings.TrimSpace(req.BannerText),
		Priority:         req.Priority,
		StartAt:          req.StartAt,
		EndAt:            req.EndAt,
		Enabled:          enabled,
		KillSwitch:       req.KillSwitch,
		PreviewOnly:      req.PreviewOnly,
		PreviewAllowUIDs: req.PreviewAllowUIDs,
		ActorAccountID:   principal.AccountID,
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.invalidateFestivalCache()
	h.recordAudit(r.Context(), auditThemeCreate, principal, audit.Succeeded, audit.Ref("festival_theme", created.ThemeID))
	h.Responder.Created(w, r, toFestivalThemeDTO(created))
}

func (h Handlers) adminPatchFestivalTheme(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	themeID := strings.TrimSpace(r.PathValue("themeId"))
	if themeID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	var req patchFestivalThemeRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	updated, err := h.Store.PatchFestivalTheme(r.Context(), themeID, api.PatchFestivalThemeInput{
		Name:             req.Name,
		Description:      req.Description,
		LogoURL:          req.LogoURL,
		ParticlePreset:   req.ParticlePreset,
		ProgressIconURL:  req.ProgressIconURL,
		SkinKey:          req.SkinKey,
		AccentColor:      req.AccentColor,
		BannerText:       req.BannerText,
		Priority:         req.Priority,
		StartAt:          req.StartAt,
		EndAt:            req.EndAt,
		Enabled:          req.Enabled,
		KillSwitch:       req.KillSwitch,
		PreviewOnly:      req.PreviewOnly,
		PreviewAllowUIDs: req.PreviewAllowUIDs,
		ActorAccountID:   principal.AccountID,
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.invalidateFestivalCache()
	h.recordAudit(r.Context(), auditThemeUpdate, principal, audit.Succeeded, audit.Ref("festival_theme", updated.ThemeID))
	h.Responder.OK(w, r, toFestivalThemeDTO(updated))
}

func (h Handlers) adminDeleteFestivalTheme(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	themeID := strings.TrimSpace(r.PathValue("themeId"))
	if themeID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	if err := h.Store.DeleteFestivalTheme(r.Context(), themeID); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.invalidateFestivalCache()
	h.recordAudit(r.Context(), auditThemeDelete, principal, audit.Succeeded, audit.Ref("festival_theme", themeID))
	h.Responder.NoContent(w, r)
}

// --- 4. Atomic Passphrase Airdrops ---

func (h Handlers) claimAirdrop(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	var req claimAirdropRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	cfg := h.settings(r.Context())
	norm := api.NormalizePassphrase(req.Passphrase)
	if norm == "" || utf8.RuneCountInString(norm) > cfg.AirdropMaxPassphraseLength {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}

	airdrop, found, err := h.Store.GetAirdropByPassphraseHash(r.Context(), api.HashPassphrase(norm))
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.airdrop_not_found")
		return
	}

	now := h.nowMillis()
	if !airdrop.Enabled || now < airdrop.StartAt || now >= airdrop.EndAt {
		h.writeErr(w, r, http.StatusGone, "playgrounds.airdrop_inactive")
		return
	}
	if airdrop.MinAccountAgeDays > 0 && h.Accounts != nil {
		acct, ok, acctErr := h.Accounts.ByAccountID(r.Context(), principal.AccountID)
		if acctErr != nil {
			h.writeStoreErr(w, r, acctErr)
			return
		}
		if !ok || acct.CreatedAt <= 0 || now-acct.CreatedAt < int64(airdrop.MinAccountAgeDays)*millisPerDay {
			h.writeErr(w, r, http.StatusForbidden, "playgrounds.airdrop_account_too_new")
			return
		}
	}

	claim, remaining, err := h.Store.ClaimAirdropAtomic(r.Context(), airdrop, principal.AccountID, principal.UID, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAirdropClaim, principal, audit.Succeeded, audit.Ref("airdrop_claim", claim.ClaimID))
	h.Responder.Created(w, r, airdropClaimReply{
		ClaimID:        claim.ClaimID,
		AirdropID:      claim.AirdropID,
		Title:          airdrop.Title,
		RewardType:     claim.RewardType,
		RewardRef:      claim.RewardRef,
		RemainingQuota: remaining,
		ClaimedAt:      claim.ClaimedAt,
	})
}

func (h Handlers) adminListAirdrops(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	items, err := h.Store.ListAirdrops(r.Context())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]airdropAdminDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toAirdropAdminDTO(it))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminCreateAirdrop(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	var req createAirdropRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	cfg := h.settings(r.Context())
	norm := api.NormalizePassphrase(req.Passphrase)
	if norm == "" || utf8.RuneCountInString(norm) > cfg.AirdropMaxPassphraseLength {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	created, err := h.Store.CreateAirdrop(r.Context(), api.CreateAirdropInput{
		AirdropID:         strings.TrimSpace(req.AirdropID),
		Title:             strings.TrimSpace(req.Title),
		Description:       strings.TrimSpace(req.Description),
		Passphrase:        norm,
		PassphraseHint:    strings.TrimSpace(req.PassphraseHint),
		RewardType:        strings.TrimSpace(req.RewardType),
		RewardRef:         strings.TrimSpace(req.RewardRef),
		TotalQuota:        req.TotalQuota,
		MinAccountAgeDays: req.MinAccountAgeDays,
		Enabled:           enabled,
		StartAt:           req.StartAt,
		EndAt:             req.EndAt,
		ActorAccountID:    principal.AccountID,
		Now:               h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAirdropCreate, principal, audit.Succeeded, audit.Ref("passphrase_airdrop", created.AirdropID))
	h.Responder.Created(w, r, toAirdropAdminDTO(created))
}

func (h Handlers) adminPatchAirdrop(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	airdropID := strings.TrimSpace(r.PathValue("airdropId"))
	if airdropID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	var req patchAirdropRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	if req.Passphrase != nil {
		cfg := h.settings(r.Context())
		norm := api.NormalizePassphrase(*req.Passphrase)
		if norm == "" || utf8.RuneCountInString(norm) > cfg.AirdropMaxPassphraseLength {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
			return
		}
		req.Passphrase = &norm
	}
	updated, err := h.Store.PatchAirdrop(r.Context(), airdropID, api.PatchAirdropInput{
		Title:             req.Title,
		Description:       req.Description,
		Passphrase:        req.Passphrase,
		PassphraseHint:    req.PassphraseHint,
		RewardType:        req.RewardType,
		RewardRef:         req.RewardRef,
		RemainingQuota:    req.RemainingQuota,
		MinAccountAgeDays: req.MinAccountAgeDays,
		Enabled:           req.Enabled,
		StartAt:           req.StartAt,
		EndAt:             req.EndAt,
		Now:               h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAirdropUpdate, principal, audit.Succeeded, audit.Ref("passphrase_airdrop", updated.AirdropID))
	h.Responder.OK(w, r, toAirdropAdminDTO(updated))
}

func (h Handlers) adminDeleteAirdrop(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	airdropID := strings.TrimSpace(r.PathValue("airdropId"))
	if airdropID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	if err := h.Store.DeleteAirdrop(r.Context(), airdropID); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAirdropDelete, principal, audit.Succeeded, audit.Ref("passphrase_airdrop", airdropID))
	h.Responder.NoContent(w, r)
}

// --- 5. Scheduled Time Capsules ---

func (h Handlers) createTimeCapsule(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	release, ok := h.admitWrite(w, r, principal.AccountID)
	if !ok {
		return
	}
	defer release()

	var req createTimeCapsuleRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	cfg := h.settings(r.Context())
	now := h.nowMillis()
	visibility := strings.TrimSpace(req.Visibility)
	if visibility == "" {
		visibility = api.CapsulePrivate
	}
	if !api.ValidCapsuleVisibility(visibility) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" || utf8.RuneCountInString(content) > cfg.TimeCapsuleMaxContentRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	maxUnlockAt := now + int64(cfg.TimeCapsuleMaxFutureDays)*millisPerDay
	if req.UnlockAt <= now || req.UnlockAt > maxUnlockAt {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}

	created, err := h.Store.CreateTimeCapsule(r.Context(), api.CreateTimeCapsuleInput{
		AccountID:     principal.AccountID,
		UID:           principal.UID,
		Title:         strings.TrimSpace(req.Title),
		Visibility:    visibility,
		UnlockAt:      req.UnlockAt,
		SealedPayload: content,
		SealedSummary: strings.TrimSpace(req.SealedSummary),
		Now:           now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toTimeCapsuleDTO(created, now))
}

func (h Handlers) listMyTimeCapsules(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	items, err := h.Store.ListMyTimeCapsules(r.Context(), principal.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	now := h.nowMillis()
	out := make([]timeCapsuleDTO, 0, len(items))
	for _, tc := range items {
		out = append(out, toTimeCapsuleDTO(tc, now))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) getTimeCapsule(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	capsuleID := strings.TrimSpace(r.PathValue("capsuleId"))
	if capsuleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	tc, found, err := h.Store.GetTimeCapsule(r.Context(), capsuleID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "playgrounds.not_found")
		return
	}
	isOwner := principal != nil && principal.AccountID == tc.AccountID
	if tc.Visibility == api.CapsulePrivate && !isOwner {
		h.writeErr(w, r, http.StatusForbidden, "playgrounds.capsule_private")
		return
	}
	h.Responder.OK(w, r, toTimeCapsuleDTO(tc, h.nowMillis()))
}

func (h Handlers) adminListTimeCapsules(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input", errs...)
		return
	}
	visibility := strings.ToLower(strings.TrimSpace(q.Get("visibility")))
	switch visibility {
	case "", "all", api.CapsulePublic, api.CapsulePrivate:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	items, total, err := h.Store.ListAdminTimeCapsules(r.Context(), visibility, strings.TrimSpace(q.Get("q")), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	now := h.nowMillis()
	out := make([]timeCapsuleDTO, 0, len(items))
	for _, tc := range items {
		out = append(out, toTimeCapsuleDTO(tc, now))
	}
	h.Responder.OK(w, r, out, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) adminDeleteTimeCapsule(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	capsuleID := strings.TrimSpace(r.PathValue("capsuleId"))
	if capsuleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "playgrounds.invalid_input")
		return
	}
	if err := h.Store.AdminDeleteTimeCapsule(r.Context(), capsuleID); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditCapsuleDelete, principal, audit.Succeeded, audit.Ref("time_capsule", capsuleID))
	h.Responder.NoContent(w, r)
}

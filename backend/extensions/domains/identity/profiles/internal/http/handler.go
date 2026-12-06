package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Handlers struct {
	Store     api.Store
	Names     api.Names
	Accounts  AccountDirectory
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me", Handle: h.Guard.RequireSession(h.getMe)},
		{Method: http.MethodPatch, Path: "/api/v1/me/profile", Handle: h.Guard.RequireActiveSession(h.patchMyProfile)},
		{Method: http.MethodGet, Path: "/api/v1/me/settings", Handle: h.Guard.RequireSession(h.getMySettings)},
		{Method: http.MethodPatch, Path: "/api/v1/me/settings", Handle: h.Guard.RequireSession(h.patchMySettings)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}", Handle: h.Guard.Optional(h.getPublicProfile)},
		{Method: http.MethodGet, Path: "/api/v1/users/availability", Handle: h.Guard.Optional(h.checkUsername)},
		{Method: http.MethodGet, Path: "/api/v1/admin/users", Permission: "admin.users.read", Handle: h.Guard.RequirePermission("admin.users.read", h.adminListUsers(false))},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/blocked", Permission: "admin.users.read", Handle: h.Guard.RequirePermission("admin.users.read", h.adminListUsers(true))},
		{Method: http.MethodPatch, Path: "/api/v1/admin/users/{uid}/profile", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminPatchProfile)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/profile/approve", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminApprove)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/profile/clear", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminClear)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "profiles"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "profiles.rate_limited", nil)
}

func (h Handlers) getMe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	prof, settings, err := h.Store.GetMe(r.Context(), p.AccountID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, MeData{Profile: toProfileData(prof), Settings: toSettingsData(settings)})
}

func (h Handlers) patchMyProfile(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdateProfileRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch, errCode := buildProfilePatch(in, p.AccountID, clock.Now(h.Clock).UnixMilli(), true)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	saved, err := h.Store.UpdateProfile(r.Context(), p.AccountID, p.UID, patch)
	if errors.Is(err, api.ErrUsernameTaken) {
		h.writeErr(w, r, http.StatusConflict, "profiles.username_taken")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toProfileData(saved))
}

func (h Handlers) getMySettings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	settings, err := h.Store.GetSettings(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toSettingsData(settings))
}

func (h Handlers) patchMySettings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdateSettingsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	fields, errCode := buildSettingsFields(in)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	saved, err := h.Store.UpdateSettings(r.Context(), p.AccountID, p.UID, fields, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toSettingsData(saved))
}

func (h Handlers) getPublicProfile(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	prof, err := h.Store.GetPublicProfile(r.Context(), uid, viewerID)
	switch {
	case err == nil:
		h.Responder.OK(w, r, toProfileData(prof))
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "profiles.blocked")
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
	}
}

func (h Handlers) checkUsername(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	var sub admission.Subject
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	raw := r.URL.Query().Get("username")
	name := profile.NormalizeUsername(raw)
	if !profile.ValidUsername(name) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_username")
		return
	}
	var exclude string
	if viewer != nil {
		exclude = viewer.AccountID
	}
	avail, err := h.Names.NameAvailable(r.Context(), name, exclude)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, UsernameAvailabilityData{Username: name, Available: avail})
}

func (h Handlers) adminListUsers(blockedOnly bool) func(http.ResponseWriter, *http.Request, access.Principal) {
	return func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"uid", "updatedAt"}, "uid", "asc")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_pagination", errs...)
			return
		}
		q := api.AdminUsersQuery{
			Page:        pg.Page,
			PageSize:    pg.PageSize,
			SortBy:      pg.SortBy,
			SortOrder:   pg.SortOrder,
			PendingOnly: r.URL.Query().Get("pendingOnly") == "true",
			BlockedOnly: blockedOnly,
		}
		if rawUID := strings.TrimSpace(r.URL.Query().Get("uid")); rawUID != "" {
			uid, err := strconv.ParseInt(rawUID, 10, 64)
			if err != nil || uid <= 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
				return
			}
			q.UID = &uid
		}
		rows, total, err := h.Store.AdminListUsers(r.Context(), q)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
			return
		}
		out := make([]ProfileData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toProfileData(row))
		}
		h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
			Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
		}})
	}
}

func (h Handlers) adminPatchProfile(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	var in UpdateProfileRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch, errCode := buildProfilePatch(in, p.AccountID, clock.Now(h.Clock).UnixMilli(), false)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	if h.Accounts == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	saved, err := h.Store.UpdateProfile(r.Context(), acc.AccountID, acc.UID, patch)
	event := audit.Event{Action: audit.Define("profiles.admin.edit"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("account", acc.AccountID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrUsernameTaken) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "profiles.username_taken")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, toProfileData(saved))
}

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	err = h.Store.AdminApproveProfile(r.Context(), uid, p.AccountID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("profiles.admin.approve"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("user", strconv.FormatInt(uid, 10)), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, map[string]any{"uid": uid, "approved": true})
}

func (h Handlers) adminClear(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	err = h.Store.AdminClearProfile(r.Context(), uid, p.AccountID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("profiles.admin.clear"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("user", strconv.FormatInt(uid, 10)), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, map[string]any{"uid": uid, "cleared": true})
}

func buildProfilePatch(in UpdateProfileRequest, editorID string, now int64, markPending bool) (api.ProfilePatch, string) {
	patch := api.ProfilePatch{EditorID: editorID, EditedAt: now}
	if markPending {
		pending := true
		patch.PendingReview = &pending
	}
	if in.Username.Set {
		if in.Username.Null {
			return patch, "profiles.invalid_username"
		}
		norm := profile.NormalizeUsername(in.Username.Value)
		if !profile.ValidUsername(norm) {
			return patch, "profiles.invalid_username"
		}
		patch.Username = &norm
	}
	if in.Nickname.Set {
		v := ""
		if !in.Nickname.Null {
			v = strings.TrimSpace(in.Nickname.Value)
			if utf8.RuneCountInString(v) > 40 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Nickname = &v
	}
	if in.Avatar.Set {
		v := ""
		if !in.Avatar.Null {
			v = strings.TrimSpace(in.Avatar.Value)
			if utf8.RuneCountInString(v) > 256 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Avatar = &v
	}
	if in.BannerImage.Set {
		v := ""
		if !in.BannerImage.Null {
			v = strings.TrimSpace(in.BannerImage.Value)
			if utf8.RuneCountInString(v) > 256 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.BannerImage = &v
	}
	if in.Signature.Set {
		v := ""
		if !in.Signature.Null {
			v = strings.TrimSpace(in.Signature.Value)
			if utf8.RuneCountInString(v) > 300 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Signature = &v
	}
	if in.Gender.Set {
		v := ""
		if !in.Gender.Null {
			v = strings.TrimSpace(in.Gender.Value)
			if utf8.RuneCountInString(v) > 32 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Gender = &v
	}
	if in.Birthday.Set {
		v := ""
		if !in.Birthday.Null {
			v = strings.TrimSpace(in.Birthday.Value)
			if v != "" {
				if _, err := time.Parse("2006-01-02", v); err != nil {
					return patch, "profiles.invalid_input"
				}
			}
		}
		patch.Birthday = &v
	}
	return patch, ""
}

func buildSettingsFields(in UpdateSettingsRequest) (map[string]any, string) {
	fields := map[string]any{}
	if in.Locale.Set {
		if in.Locale.Null || !expression.IsCanonicalBCP47(strings.TrimSpace(in.Locale.Value)) {
			return nil, "profiles.invalid_locale"
		}
		fields["locale"] = strings.TrimSpace(in.Locale.Value)
	}
	if in.Timezone.Set {
		tz := strings.TrimSpace(in.Timezone.Value)
		if in.Timezone.Null || tz == "" {
			return nil, "profiles.invalid_timezone"
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, "profiles.invalid_timezone"
		}
		fields["timezone"] = tz
	}
	if in.UnitSystem.Set {
		u := strings.TrimSpace(in.UnitSystem.Value)
		if in.UnitSystem.Null || (u != "metric" && u != "imperial") {
			return nil, "profiles.invalid_unit_system"
		}
		fields["unitSystem"] = u
	}
	if in.ReducedMotion.Set && !in.ReducedMotion.Null {
		fields["reducedMotion"] = in.ReducedMotion.Value
	}
	if in.ThemeType.Set {
		t := strings.TrimSpace(in.ThemeType.Value)
		if in.ThemeType.Null || (t != "system" && t != "light" && t != "dark") {
			return nil, "profiles.invalid_input"
		}
		fields["themeType"] = t
	}
	if in.ThemeColor.Set && !in.ThemeColor.Null {
		fields["themeColor"] = strings.TrimSpace(in.ThemeColor.Value)
	}
	if in.ThemeColorCustom.Set && !in.ThemeColorCustom.Null {
		fields["themeColorCustom"] = strings.TrimSpace(in.ThemeColorCustom.Value)
	}
	if in.Wallpaper.Set && !in.Wallpaper.Null {
		fields["wallpaper"] = strings.TrimSpace(in.Wallpaper.Value)
	}
	setBool := func(opt transport.Optional[bool], key string) {
		if opt.Set && !opt.Null {
			fields[key] = opt.Value
		}
	}
	setBool(in.ColoredSidebar, "coloredSidebar")
	setBool(in.DataSaverMode, "dataSaverMode")
	setBool(in.NoSearchRecommendations, "noSearchRecommendations")
	setBool(in.NoRelatedVideos, "noRelatedVideos")
	setBool(in.NoRecentSearch, "noRecentSearch")
	setBool(in.NoViewHistory, "noViewHistory")
	setBool(in.OpenInNewWindow, "openInNewWindow")
	setBool(in.DevMode, "devMode")
	setBool(in.SharpAppearanceMode, "sharpAppearanceMode")
	setBool(in.FlatAppearanceMode, "flatAppearanceMode")
	setBool(in.ShowCSSDoodle, "showCssDoodle")
	if in.Privacy.Set {
		if in.Privacy.Null {
			return nil, "profiles.invalid_input"
		}
		priv := in.Privacy.Value
		for _, v := range []string{priv.Favorites, priv.Following, priv.Followers, priv.History, priv.LinkedAccounts, priv.Website} {
			if v != "" && v != "public" && v != "followers" && v != "private" {
				return nil, "profiles.invalid_input"
			}
		}
		fields["privacy"] = api.PrivacySettings{
			Favorites:      priv.Favorites,
			Following:      priv.Following,
			Followers:      priv.Followers,
			History:        priv.History,
			LinkedAccounts: priv.LinkedAccounts,
			Website:        priv.Website,
		}
	}
	return fields, ""
}

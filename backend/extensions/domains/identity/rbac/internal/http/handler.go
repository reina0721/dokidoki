package http

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// GovernanceGuard structurally matches accounts.governance-guard@1.0.0.
type GovernanceGuard interface {
	CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (string, error)
	CheckRoleAssignment(ctx context.Context, actorAccountID string, targetUID int64, nextRoles []string) (string, error)
	IsProtectedRole(roleName string) bool
}

type roleLookup interface {
	GetRole(ctx context.Context, roleID string) (api.RoleRecord, error)
}

type roleMetaUpdater interface {
	UpdateRoleMeta(ctx context.Context, roleID, actorID, category, color, description string, now int64) (api.RoleRecord, error)
}

type roleHolderLister interface {
	ListRoleUsers(ctx context.Context, roleID string, page, pageSize int) ([]api.RoleHolder, int64, error)
}

type Handler struct {
	Repo       api.Repository
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Clock      clock.Source
	Governance GovernanceGuard
}

func New(repo api.Repository, guard Guard, responder transport.Responder, recorder audit.Recorder, clk clock.Source) *Handler {
	return &Handler{Repo: repo, Guard: guard, Responder: responder, Audit: recorder, Clock: clk}
}

func (h *Handler) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me/permissions", Handle: h.Guard.RequireSession(h.getMyPermissions)},
		{Method: http.MethodGet, Path: "/api/v1/admin/rbac/permissions", Permission: "admin.rbac.permissions.read", Handle: h.Guard.RequirePermission("admin.rbac.permissions.read", h.listPermissions)},
		{Method: http.MethodPost, Path: "/api/v1/admin/rbac/permissions", Permission: "admin.rbac.permissions.write", Handle: h.Guard.RequireBearerOnly("admin.rbac.permissions.write", h.createPermission)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/rbac/permissions/{permissionId}", Permission: "admin.rbac.permissions.write", Handle: h.Guard.RequireBearerOnly("admin.rbac.permissions.write", h.deletePermission)},
		{Method: http.MethodGet, Path: "/api/v1/admin/rbac/roles", Permission: "admin.rbac.roles.read", Handle: h.Guard.RequirePermission("admin.rbac.roles.read", h.listRoles)},
		{Method: http.MethodPost, Path: "/api/v1/admin/rbac/roles", Permission: "admin.rbac.roles.write", Handle: h.Guard.RequireBearerOnly("admin.rbac.roles.write", h.createRole)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/rbac/roles/{roleId}", Permission: "admin.rbac.roles.write", Handle: h.Guard.RequireBearerOnly("admin.rbac.roles.write", h.updateRole)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/rbac/roles/{roleId}", Permission: "admin.rbac.roles.write", Handle: h.Guard.RequireBearerOnly("admin.rbac.roles.write", h.deleteRole)},
		{Method: http.MethodGet, Path: "/api/v1/admin/rbac/roles/{roleId}/users", Permission: "admin.rbac.users.read", Handle: h.Guard.RequirePermission("admin.rbac.users.read", h.listRoleUsers)},
		{Method: http.MethodPut, Path: "/api/v1/admin/rbac/roles/{roleId}/permissions", Permission: "admin.rbac.roles.write", Handle: h.Guard.RequireBearerOnly("admin.rbac.roles.write", h.setRolePermissions)},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/{uid}/roles", Permission: "admin.rbac.users.read", Handle: h.Guard.RequirePermission("admin.rbac.users.read", h.getUserRoles)},
		{Method: http.MethodPut, Path: "/api/v1/admin/users/{uid}/roles", Permission: "admin.rbac.users.write", Handle: h.Guard.RequireBearerOnly("admin.rbac.users.write", h.setUserRoles)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "rbac"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h *Handler) listPermissions(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_pagination", errs...)
		return
	}
	q := api.SearchQuery{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Query:    strings.TrimSpace(r.URL.Query().Get("query")),
		Category: strings.TrimSpace(r.URL.Query().Get("category")),
	}
	rows, total, err := h.Repo.ListPermissions(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	out := make([]PermissionData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toPermissionData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h *Handler) createPermission(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreatePermissionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	if !permissionCodeRe.MatchString(in.Code) || (in.Color != "" && !hexColorRe.MatchString(in.Color)) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	id, err := entropy.UUIDv7(nil)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	now := clock.Now(h.Clock).UnixMilli()
	rec, err := h.Repo.CreatePermission(r.Context(), api.PermissionRecord{
		PermissionID: id,
		Code:         in.Code,
		Category:     strings.TrimSpace(in.Category),
		Color:        in.Color,
		Description:  strings.TrimSpace(in.Description),
		CreatorID:    p.AccountID,
		EditorID:     p.AccountID,
		CreatedAt:    now,
		EditedAt:     now,
	})
	event := audit.Event{Action: audit.Define("rbac.permission.create"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("permission", id), Outcome: audit.Succeeded}
	if err != nil {
		if errors.Is(err, api.ErrDuplicate) {
			event.Outcome = audit.Denied
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusConflict, "rbac.permission_exists")
			return
		}
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.Created(w, r, toPermissionData(rec))
}

func (h *Handler) deletePermission(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	permID := strings.TrimSpace(r.PathValue("permissionId"))
	if permID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	err := h.Repo.DeletePermission(r.Context(), permID)
	event := audit.Event{Action: audit.Define("rbac.permission.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("permission", permID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrAbsent):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "rbac.permission_not_found")
	case errors.Is(err, api.ErrRBACAssigned):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "rbac.permission_assigned")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
	}
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_pagination", errs...)
		return
	}
	q := api.SearchQuery{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Query:    strings.TrimSpace(r.URL.Query().Get("query")),
		Category: strings.TrimSpace(r.URL.Query().Get("category")),
	}
	rows, total, err := h.Repo.ListRoles(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	out := make([]RoleData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toRoleData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateRoleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || (in.Color != "" && !hexColorRe.MatchString(in.Color)) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	id, err := entropy.UUIDv7(nil)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	now := clock.Now(h.Clock).UnixMilli()
	rec, err := h.Repo.CreateRole(r.Context(), api.RoleRecord{
		RoleID:      id,
		Name:        in.Name,
		Category:    strings.TrimSpace(in.Category),
		Color:       in.Color,
		Description: strings.TrimSpace(in.Description),
		Permissions: []string{},
		CreatorID:   p.AccountID,
		EditorID:    p.AccountID,
		CreatedAt:   now,
		EditedAt:    now,
	})
	event := audit.Event{Action: audit.Define("rbac.role.create"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("role", id), Outcome: audit.Succeeded}
	if err != nil {
		if errors.Is(err, api.ErrDuplicate) {
			event.Outcome = audit.Denied
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusConflict, "rbac.role_exists")
			return
		}
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.Created(w, r, toRoleData(rec))
}

func (h *Handler) resolveRoleByID(ctx context.Context, roleID string) (api.RoleRecord, bool, error) {
	if rl, ok := h.Repo.(roleLookup); ok {
		rec, err := rl.GetRole(ctx, roleID)
		if errors.Is(err, api.ErrAbsent) {
			return api.RoleRecord{}, false, nil
		}
		if err != nil {
			return api.RoleRecord{}, false, err
		}
		return rec, true, nil
	}
	rows, _, err := h.Repo.ListRoles(ctx, api.SearchQuery{Page: 1, PageSize: 100})
	if err != nil {
		return api.RoleRecord{}, false, err
	}
	for _, row := range rows {
		if row.RoleID == roleID {
			return row, true, nil
		}
	}
	return api.RoleRecord{}, false, nil
}

func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	roleID := strings.TrimSpace(r.PathValue("roleId"))
	if roleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	var in UpdateRoleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.Color != "" && !hexColorRe.MatchString(in.Color) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	updater, ok := h.Repo.(roleMetaUpdater)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	rec, err := updater.UpdateRoleMeta(r.Context(), roleID, p.AccountID, strings.TrimSpace(in.Category), in.Color, strings.TrimSpace(in.Description), clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("rbac.role.update"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("role", roleID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toRoleData(rec))
	case errors.Is(err, api.ErrAbsent):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "rbac.role_not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
	}
}

func (h *Handler) listRoleUsers(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	roleID := strings.TrimSpace(r.PathValue("roleId"))
	if roleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_pagination", errs...)
		return
	}
	lister, ok := h.Repo.(roleHolderLister)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	rows, total, err := lister.ListRoleUsers(r.Context(), roleID, pg.Page, pg.PageSize)
	if errors.Is(err, api.ErrAbsent) {
		h.writeErr(w, r, http.StatusNotFound, "rbac.role_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
		return
	}
	out := make([]RoleHolderData, 0, len(rows))
	for _, row := range rows {
		roles := row.Roles
		if roles == nil {
			roles = []string{}
		}
		item := RoleHolderData{
			AccountID: row.AccountID,
			UID:       row.UID,
			Email:     row.Email,
			Roles:     roles,
		}
		if row.CreatedAt > 0 {
			item.CreatedAt = formatMillis(row.CreatedAt)
		}
		out = append(out, item)
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	roleID := strings.TrimSpace(r.PathValue("roleId"))
	if roleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	event := audit.Event{Action: audit.Define("rbac.role.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("role", roleID), Outcome: audit.Succeeded}
	if h.Governance != nil {
		rec, found, lookupErr := h.resolveRoleByID(r.Context(), roleID)
		if lookupErr != nil {
			event.Outcome = audit.Failed
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
			return
		}
		if found && h.Governance.IsProtectedRole(rec.Name) {
			event.Outcome = audit.Denied
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusConflict, "rbac.system_role_protected")
			return
		}
	}
	err := h.Repo.DeleteRole(r.Context(), roleID)
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrAbsent):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "rbac.role_not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
	}
}

func (h *Handler) setRolePermissions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	roleID := strings.TrimSpace(r.PathValue("roleId"))
	if roleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	var in SetRolePermissionsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	perms, ok := dedupeTrimmed(in.Permissions)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	rec, err := h.Repo.SetRolePermissions(r.Context(), roleID, p.AccountID, perms, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("rbac.role.permissions.set"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("role", roleID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toRoleData(rec))
	case errors.Is(err, api.ErrAbsent):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "rbac.role_not_found")
	case errors.Is(err, api.ErrRBACReference):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.reference_not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
	}
}

func (h *Handler) getMyPermissions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	rec, err := h.Repo.GetUserRoles(r.Context(), p.UID)
	switch {
	case err == nil:
		roleNames := rec.RoleNames
		if roleNames == nil {
			roleNames = []string{}
		}
		permSet := make(map[string]struct{})
		if slices.Contains(roleNames, "super_admin") {
			permSet["*"] = struct{}{}
		}
		for _, role := range rec.Roles {
			for _, code := range role.Permissions {
				if trimmed := strings.TrimSpace(code); trimmed != "" {
					permSet[trimmed] = struct{}{}
				}
			}
		}
		perms := make([]string, 0, len(permSet))
		for code := range permSet {
			perms = append(perms, code)
		}
		slices.Sort(perms)
		h.Responder.OK(w, r, MyPermissionsData{
			AccountID:   rec.AccountID,
			UID:         rec.UID,
			Roles:       roleNames,
			Permissions: perms,
		})
	case errors.Is(err, api.ErrAbsent):
		h.writeErr(w, r, http.StatusNotFound, "rbac.user_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
	}
}

func (h *Handler) getUserRoles(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_uid")
		return
	}
	rec, err := h.Repo.GetUserRoles(r.Context(), uid)
	switch {
	case err == nil:
		roles := make([]RoleData, 0, len(rec.Roles))
		for _, role := range rec.Roles {
			roles = append(roles, toRoleData(role))
		}
		h.Responder.OK(w, r, UserRolesData{
			AccountID: rec.AccountID,
			UID:       rec.UID,
			Email:     rec.Email,
			RoleNames: rec.RoleNames,
			Roles:     roles,
		})
	case errors.Is(err, api.ErrAbsent):
		h.writeErr(w, r, http.StatusNotFound, "rbac.user_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
	}
}

func (h *Handler) setUserRoles(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_uid")
		return
	}
	var in SetUserRolesRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	roles, ok := dedupeTrimmed(in.Roles)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.invalid_input")
		return
	}
	event := audit.Event{Action: audit.Define("rbac.user.roles.set"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("user", strconv.FormatInt(uid, 10)), Outcome: audit.Succeeded}
	if h.Governance != nil {
		violation, gErr := h.Governance.CheckRoleAssignment(r.Context(), p.AccountID, uid, roles)
		if gErr != nil {
			event.Outcome = audit.Failed
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
			return
		}
		switch violation {
		case "self_action_forbidden":
			event.Outcome = audit.Denied
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusConflict, "rbac.self_role_revoke_forbidden")
			return
		case "last_super_admin_protected":
			event.Outcome = audit.Denied
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusConflict, "rbac.last_super_admin_protected")
			return
		case "privilege_hierarchy_denied":
			event.Outcome = audit.Denied
			audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusForbidden, "rbac.privilege_hierarchy_denied")
			return
		}
	}
	err = h.Repo.SetUserRoles(r.Context(), uid, roles, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, map[string]any{"uid": uid, "roles": roles})
	case errors.Is(err, api.ErrAbsent):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "rbac.user_not_found")
	case errors.Is(err, api.ErrRBACReference):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "rbac.reference_not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "rbac.service_unavailable")
	}
}

func toPermissionData(r api.PermissionRecord) PermissionData {
	return PermissionData{
		PermissionID: r.PermissionID,
		Code:         r.Code,
		Category:     r.Category,
		Color:        r.Color,
		Description:  r.Description,
		Assigned:     r.Assigned,
		CreatedAt:    formatMillis(r.CreatedAt),
		UpdatedAt:    formatMillis(r.EditedAt),
	}
}

func toRoleData(r api.RoleRecord) RoleData {
	perms := r.Permissions
	if perms == nil {
		perms = []string{}
	}
	return RoleData{
		RoleID:      r.RoleID,
		Name:        r.Name,
		Category:    r.Category,
		Color:       r.Color,
		Description: r.Description,
		Permissions: perms,
		HolderCount: r.HolderCount,
		CreatedAt:   formatMillis(r.CreatedAt),
		UpdatedAt:   formatMillis(r.EditedAt),
	}
}

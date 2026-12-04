package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Management struct{ *RBAC }

func publicID(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		// A legacy, non-JSON identifier must still fail the final response
		// encoder after the store operation, just as the original value did.
		return json.RawMessage{0}
	}
	return raw
}

func accountError(err error) error {
	var absent interface {
		error
		AccountAbsent() bool
	}
	if errors.Is(err, mongo.ErrNoDocuments) || errors.As(err, &absent) && absent.AccountAbsent() {
		return errors.Join(api.ErrAbsent, err)
	}
	return err
}
func publicPath(r RBACPath) api.RBACPath {
	out := api.RBACPath{ID: publicID(r.ID), Version: r.Version, UUID: r.UUID, Path: r.Path, Type: r.Type, Color: r.Color, Description: r.Description, Creator: r.Creator, Editor: r.Editor, Created: r.Created, Edited: r.Edited, IsAssignedOnce: r.IsAssignedOnce}
	return out
}
func publicRole(r RBACRole) api.RBACRole {
	out := api.RBACRole{ID: publicID(r.ID), Version: r.Version, UUID: r.UUID, Name: r.Name, Type: r.Type, Color: r.Color, Description: r.Description, Permissions: r.Permissions, Creator: r.Creator, Editor: r.Editor, Created: r.Created, Edited: r.Edited}
	if r.Paths != nil {
		ps := mapRows(*r.Paths, publicPath)
		out.Paths = &ps
	}
	return out
}
func publicUser(r RBACUserRoles) api.RBACUserRoles {
	out := api.RBACUserRoles{ID: publicID(r.ID), UID: r.UID, UUID: r.UUID, Username: r.Username, Nickname: r.Nickname, Avatar: r.Avatar}
	out.Roles = mapRows(r.Roles, publicRole)
	return out
}
func mapRows[T, U any](rows []T, f func(T) U) []U {
	if rows == nil {
		return nil
	}
	out := make([]U, len(rows))
	for i, r := range rows {
		out[i] = f(r)
	}
	return out
}
func (m Management) CreatePath(ctx context.Context, r api.RBACPath) (api.RBACPath, error) {
	row, err := m.RBAC.CreatePath(ctx, RBACPath{Version: r.Version, UUID: r.UUID, Path: r.Path, Type: r.Type, Color: r.Color, Description: r.Description, Creator: r.Creator, Editor: r.Editor, Created: r.Created, Edited: r.Edited, IsAssignedOnce: r.IsAssignedOnce})
	return publicPath(row), err
}
func (m Management) ListPaths(ctx context.Context, q api.RBACSearch) ([]api.RBACPath, int64, error) {
	rows, n, err := m.RBAC.ListPaths(ctx, RBACSearch(q))
	return mapRows(rows, publicPath), n, err
}
func (m Management) CreateRole(ctx context.Context, r api.RBACRole) (api.RBACRole, error) {
	row, err := m.RBAC.CreateRole(ctx, RBACRole{Version: r.Version, UUID: r.UUID, Name: r.Name, Type: r.Type, Color: r.Color, Description: r.Description, Permissions: r.Permissions, Creator: r.Creator, Editor: r.Editor, Created: r.Created, Edited: r.Edited})
	return publicRole(row), err
}
func (m Management) ListRoles(ctx context.Context, q api.RBACSearch) ([]api.RBACRole, int64, error) {
	rows, n, err := m.RBAC.ListRoles(ctx, RBACSearch(q))
	return mapRows(rows, publicRole), n, err
}
func (m Management) SetPermissions(ctx context.Context, name, actor string, paths []string, now int64) (api.RBACRole, error) {
	r, err := m.RBAC.SetPermissions(ctx, name, actor, paths, now)
	return publicRole(r), accountError(err)
}
func (m Management) SetUserRoles(ctx context.Context, user Subject, roles []string, now int64) error {
	return accountError(m.RBAC.SetUserRoles(ctx, user, roles, now))
}
func (m Management) UserRoles(ctx context.Context, uid int64) (api.RBACUserRoles, error) {
	r, err := m.RBAC.UserRoles(ctx, uid)
	return publicUser(r), accountError(err)
}

func (m Management) RemoveRole(ctx context.Context, name string) (api.Deletion, error) {
	return api.DeleteResult(m.DeleteRoleMatched(ctx, name))
}

func (m Management) RemovePath(ctx context.Context, name string) (api.Deletion, error) {
	return api.DeleteResult(m.DeletePathMatched(ctx, name))
}

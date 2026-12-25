package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

func (r *RBAC) CreateRole(ctx context.Context, rec api.RoleRecord) (api.RoleRecord, error) {
	if r.Store == nil {
		return api.RoleRecord{}, errors.New("rbac store unavailable")
	}
	perms := rec.Permissions
	if perms == nil {
		perms = []string{}
	}
	doc := roleDoc{
		RoleID:      rec.RoleID,
		Name:        rec.Name,
		Category:    rec.Category,
		Color:       rec.Color,
		Description: rec.Description,
		Permissions: perms,
		Creator:     rec.CreatorID,
		Editor:      rec.EditorID,
		Created:     rec.CreatedAt,
		Edited:      rec.EditedAt,
	}
	err := r.Store.Collection(rbacRoles).InsertOne(ctx, doc)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return api.RoleRecord{}, api.ErrDuplicate
	}
	if err == nil && r.Cache != nil {
		r.Cache.InvalidateAll()
	}
	rec.Permissions = perms
	return rec, err
}

func (r *RBAC) GetRole(ctx context.Context, roleID string) (api.RoleRecord, error) {
	if r.Store == nil {
		return api.RoleRecord{}, errors.New("rbac store unavailable")
	}
	var row roleDoc
	err := r.Store.Collection(rbacRoles).FindOne(ctx, datastore.Eq("roleUuid", roleID), datastore.FindOneOptions{}, &row)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RoleRecord{}, api.ErrAbsent
	}
	if err != nil {
		return api.RoleRecord{}, err
	}
	return toRoleRecord(row), nil
}

type roleHolderDirectory interface {
	ListByRole(ctx context.Context, role string, page, pageSize int) ([]AccountSummary, int64, error)
	CountByRoles(ctx context.Context, roles []string) (map[string]int64, error)
}

func (r *RBAC) UpdateRoleMeta(ctx context.Context, roleID, actorID, category, color, description string, now int64) (api.RoleRecord, error) {
	if r.Store == nil {
		return api.RoleRecord{}, errors.New("rbac store unavailable")
	}
	var updated roleDoc
	err := r.Store.Collection(rbacRoles).FindOneAndUpdate(
		ctx,
		datastore.Eq("roleUuid", roleID),
		datastore.NewMutation().
			Set("roleType", category).
			Set("roleColor", color).
			Set("roleDescription", description).
			Set("lastEditorUuid", actorID).
			Set("editDateTime", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RoleRecord{}, api.ErrAbsent
	}
	if err != nil {
		return api.RoleRecord{}, err
	}
	return toRoleRecord(updated), nil
}

func (r *RBAC) ListRoleUsers(ctx context.Context, roleID string, page, pageSize int) ([]api.RoleHolder, int64, error) {
	rec, err := r.GetRole(ctx, roleID)
	if err != nil {
		return nil, 0, err
	}
	hd, ok := r.Accounts.(roleHolderDirectory)
	if !ok {
		return []api.RoleHolder{}, 0, nil
	}
	rows, total, err := hd.ListByRole(ctx, rec.Name, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.RoleHolder, 0, len(rows))
	for _, row := range rows {
		out = append(out, api.RoleHolder{
			AccountID: row.AccountID,
			UID:       row.UID,
			Email:     row.Email,
			Roles:     row.Roles,
			CreatedAt: row.CreatedAt,
		})
	}
	return out, total, nil
}

func (r *RBAC) DeleteRole(ctx context.Context, roleID string) error {
	if r.Store == nil {
		return errors.New("rbac store unavailable")
	}
	deleted, err := r.Store.Collection(rbacRoles).DeleteOne(ctx, datastore.Eq("roleUuid", roleID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrAbsent
	}
	if r.Cache != nil {
		r.Cache.InvalidateAll()
	}
	return nil
}

func (r *RBAC) SetRolePermissions(ctx context.Context, roleID, actorID string, codes []string, now int64) (api.RoleRecord, error) {
	if r.Store == nil {
		return api.RoleRecord{}, errors.New("rbac store unavailable")
	}
	if codes == nil {
		codes = []string{}
	}
	var updated roleDoc
	err := r.Store.WithinTx(ctx, func(tx context.Context) error {
		if err := lockRBACReferences(tx, r.Store.Collection(rbacPaths), "apiPath", codes); err != nil {
			return err
		}
		err := r.Store.Collection(rbacRoles).FindOneAndUpdate(
			tx,
			datastore.Eq("roleUuid", roleID),
			datastore.NewMutation().
				Set("apiPathPermissions", codes).
				Set("lastEditorUuid", actorID).
				Set("editDateTime", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrAbsent
		}
		return err
	})
	if err == nil && r.Cache != nil {
		r.Cache.InvalidateAll()
	}
	return toRoleRecord(updated), err
}

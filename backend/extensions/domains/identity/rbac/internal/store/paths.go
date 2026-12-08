package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

func (r *RBAC) CreatePermission(ctx context.Context, rec api.PermissionRecord) (api.PermissionRecord, error) {
	if r.Store == nil {
		return api.PermissionRecord{}, errors.New("rbac store unavailable")
	}
	doc := permissionDoc{
		PermissionID: rec.PermissionID,
		Code:         rec.Code,
		Category:     rec.Category,
		Color:        rec.Color,
		Description:  rec.Description,
		Creator:      rec.CreatorID,
		Editor:       rec.EditorID,
		Created:      rec.CreatedAt,
		Edited:       rec.EditedAt,
	}
	err := r.Store.Collection(rbacPaths).InsertOne(ctx, doc)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return api.PermissionRecord{}, api.ErrDuplicate
	}
	return rec, err
}

func (r *RBAC) DeletePermission(ctx context.Context, permissionID string) error {
	if r.Store == nil {
		return errors.New("rbac store unavailable")
	}
	err := r.Store.WithinTx(ctx, func(tx context.Context) error {
		var doc permissionDoc
		err := r.Store.Collection(rbacPaths).FindOneAndDelete(tx, datastore.Eq("apiPathUuid", permissionID), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrAbsent
		}
		if err != nil {
			return err
		}
		err = r.Store.Collection(rbacRoles).FindOne(tx, datastore.Eq("apiPathPermissions", doc.Code), datastore.FindOneOptions{Projection: []string{"_id"}}, nil)
		if errors.Is(err, datastore.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return api.ErrRBACAssigned // Roll back the deletion.
	})
	if err == nil && r.Cache != nil {
		r.Cache.InvalidateAll()
	}
	return err
}

package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

func lockRBACReferences(ctx context.Context, c datastore.Collection, key string, values []string) error {
	if len(values) == 0 {
		return nil
	}
	marker := "_rbacRef_" + datastore.NewID()
	matched, err := c.UpdateMany(
		ctx,
		datastore.And(datastore.In(key, values), datastore.Exists(marker, false)),
		datastore.NewMutation().Set(marker, true),
	)
	if err != nil {
		return err
	}
	if matched.Matched != int64(len(values)) {
		return api.ErrRBACReference
	}
	_, err = c.UpdateMany(
		ctx,
		datastore.And(datastore.In(key, values), datastore.Eq(marker, true)),
		datastore.NewMutation().Unset(marker),
	)
	return err
}

func (r *RBAC) SetUserRoles(ctx context.Context, uid int64, roles []string, now int64) error {
	if r.Store == nil {
		return errors.New("rbac store unavailable")
	}
	if err := r.ensureSeededCatalog(ctx); err != nil {
		return err
	}
	if r.Accounts == nil {
		return errors.New("account directory unavailable")
	}
	summary, found, err := r.Accounts.ByUID(ctx, uid)
	if err != nil {
		return err
	}
	if !found {
		return api.ErrAbsent
	}
	// Verify referenced roles exist in rbac's own store before updating accounts' store
	// (no cross-extension shared database transaction).
	if len(roles) > 0 {
		count, err := r.Store.Collection(rbacRoles).Count(ctx, datastore.In("roleName", roles))
		if err != nil {
			return err
		}
		if count != int64(len(roles)) {
			return api.ErrRBACReference
		}
	}
	err = accountError(r.Grants.SetRoles(ctx, summary.AccountID, roles, now))
	if err == nil && r.Cache != nil {
		r.Cache.InvalidateAccount(summary.AccountID)
	}
	return err
}

func (r *RBAC) GetUserRoles(ctx context.Context, uid int64) (api.UserRolesRecord, error) {
	if r.Store == nil {
		return api.UserRolesRecord{}, errors.New("rbac store unavailable")
	}
	if err := r.ensureSeededCatalog(ctx); err != nil {
		return api.UserRolesRecord{}, err
	}
	if r.Accounts == nil {
		return api.UserRolesRecord{}, errors.New("account directory unavailable")
	}
	summary, found, err := r.Accounts.ByUID(ctx, uid)
	if err != nil {
		return api.UserRolesRecord{}, err
	}
	if !found {
		return api.UserRolesRecord{}, api.ErrAbsent
	}
	out := api.UserRolesRecord{
		AccountID: summary.AccountID,
		UID:       summary.UID,
		Email:     summary.Email,
		RoleNames: summary.Roles,
		Roles:     []api.RoleRecord{},
	}
	if out.RoleNames == nil {
		out.RoleNames = []string{}
	}
	if len(summary.Roles) == 0 {
		return out, nil
	}
	var docs []roleDoc
	if err := r.Store.Collection(rbacRoles).Find(ctx, datastore.In("roleName", summary.Roles), datastore.FindOptions{}, &docs); err != nil {
		return api.UserRolesRecord{}, err
	}
	for _, d := range docs {
		out.Roles = append(out.Roles, toRoleRecord(d))
	}
	return out, nil
}

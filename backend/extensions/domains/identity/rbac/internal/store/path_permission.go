package store

import (
	"context"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
)

const rbacPermCacheTTL = 15 * time.Second

func hasSuperAdminRole(roles []string) bool {
	return slices.Contains(roles, "super_admin")
}

type Roles struct {
	Store    datastore.Store
	Accounts AccountDirectory
	Cache    hotcache.Namespace
}

func NewRoles(ds datastore.Store, accounts AccountDirectory, factory hotcache.Factory) (*Roles, error) {
	r := &Roles{Store: ds, Accounts: accounts}
	if factory != nil {
		ns, err := factory.Namespace(hotcache.Spec{
			Name:       "rbac-permissions",
			MaxEntries: 4096,
			DefaultTTL: rbacPermCacheTTL,
		})
		if err != nil {
			return nil, err
		}
		r.Cache = ns
	}
	return r, nil
}

func (p *Roles) InvalidateAccount(accountID string) {
	if p != nil && p.Cache != nil && accountID != "" {
		p.Cache.Delete(accountID)
	}
}

func (p *Roles) InvalidateAll() {
	if p != nil && p.Cache != nil {
		p.Cache.Purge()
	}
}

func (p *Roles) LookupPermission(ctx context.Context, principal access.Principal, permission string) (bool, error) {
	if p == nil || p.Accounts == nil || p.Store == nil || principal.AccountID == "" || permission == "" {
		return false, nil
	}
	if p.Cache == nil {
		return p.LookupPermissionDirect(ctx, principal, permission)
	}
	perms, err := hotcache.GetOrLoad(ctx, p.Cache, principal.AccountID, func(loadCtx context.Context) (map[string]struct{}, error) {
		return p.loadAccountPermissions(loadCtx, principal.AccountID)
	})
	if err != nil {
		return false, err
	}
	_, ok := perms[permission]
	if !ok {
		_, ok = perms["*"]
	}
	return ok, nil
}

// LookupPermissionDirect bypasses L1 cache and queries the store directly (used by RequireBearerOnly).
func (p *Roles) LookupPermissionDirect(ctx context.Context, principal access.Principal, permission string) (bool, error) {
	if p == nil || p.Accounts == nil || p.Store == nil || principal.AccountID == "" || permission == "" {
		return false, nil
	}
	summary, found, err := p.Accounts.ByAccountID(ctx, principal.AccountID)
	if err != nil || !found || len(summary.Roles) == 0 {
		return false, err
	}
	if hasSuperAdminRole(summary.Roles) {
		return true, nil
	}
	return p.rolesHavePermission(ctx, summary.Roles, permission)
}

func (p *Roles) loadAccountPermissions(ctx context.Context, accountID string) (map[string]struct{}, error) {
	summary, found, err := p.Accounts.ByAccountID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	set := make(map[string]struct{})
	if !found || len(summary.Roles) == 0 {
		return set, nil
	}
	if hasSuperAdminRole(summary.Roles) {
		set["*"] = struct{}{}
	}
	var rows []struct {
		Permissions []string `store:"apiPathPermissions"`
	}
	if err := p.Store.Collection(rbacRoles).Find(
		ctx,
		datastore.In("roleName", summary.Roles),
		datastore.FindOptions{Projection: []string{"apiPathPermissions"}},
		&rows,
	); err != nil {
		return nil, err
	}
	for _, row := range rows {
		for _, code := range row.Permissions {
			set[code] = struct{}{}
		}
	}
	return set, nil
}

func (p *Roles) rolesHavePermission(ctx context.Context, roleNames []string, permission string) (bool, error) {
	n, err := p.Store.Collection(rbacRoles).Count(ctx, datastore.And(
		datastore.In("roleName", roleNames),
		datastore.In("apiPathPermissions", []string{permission, "*"}),
	))
	return err == nil && n > 0, err
}

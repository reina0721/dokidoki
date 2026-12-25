package store

import (
	"context"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/domain"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

const (
	rbacPaths = "rbac-api-lists"
	rbacRoles = "rbac-roles"
)

var (
	ErrRBACAssigned  = api.ErrRBACAssigned
	ErrRBACReference = api.ErrRBACReference
)

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type RoleWriter interface {
	SetRoles(context.Context, string, []string, int64) error
}

type CacheInvalidator interface {
	InvalidateAccount(accountID string)
	InvalidateAll()
}

type RBAC struct {
	Observer   telemetry.Observer
	Store      datastore.Store
	Grants     RoleWriter
	Accounts   AccountDirectory
	Cache      CacheInvalidator
	Clock      clock.Source
	AutoSeed   bool
	reconciled atomic.Bool
}

package api

import "github.com/reina0721/dokidoki/backend/contracts/domain"

import "context"

// AccountSummary is the narrow cross-leaf projection exposed via accounts.directory@1
// so profiles and rbac never read user-auths directly.
// Declared as an unnamed struct alias so sibling consumers bind statically without
// importing accounts/api.
type AccountSummary = domain.AccountSummary

// Directory provides narrow read-only account lookups for sibling domains.
type Directory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
	ListByRole(ctx context.Context, role string, page, pageSize int) ([]AccountSummary, int64, error)
	CountByRoles(ctx context.Context, roles []string) (map[string]int64, error)
}

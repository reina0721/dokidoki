package engine

import "github.com/reina0721/dokidoki/backend/contracts/domain"

import "context"

// NoticeEvent structurally matches notifications.inbox@1 without importing notifications/api.
type NoticeEvent = domain.NoticeEvent

// FanoutEvent structurally matches notifications.inbox@1 without importing notifications/api.
type FanoutEvent = domain.FanoutEvent

// NotificationInbox structurally matches notifications.inbox@1.
type NotificationInbox interface {
	Notify(ctx context.Context, ev NoticeEvent) error
	EnqueueFanout(ctx context.Context, ev FanoutEvent) error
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

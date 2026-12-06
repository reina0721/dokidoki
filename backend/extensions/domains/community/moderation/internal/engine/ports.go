package engine

import "context"

// NoticeEvent structurally matches notifications.inbox@1 without importing notifications/api.
type NoticeEvent = struct {
	RecipientAccountID string
	Category           string
	EventType          string
	ActorAccountID     string
	ActorUID           int64
	TargetKind         string
	TargetID           string
	Title              string
	Summary            string
	LinkPath           string
	Priority           string
}

// FanoutEvent structurally matches notifications.inbox@1 without importing notifications/api.
type FanoutEvent = struct {
	AuthorAccountID       string
	AuthorUID             int64
	EventType             string
	TargetKind            string
	TargetID              string
	Title                 string
	Summary               string
	LinkPath              string
	ExplicitSubscriberIDs []string
	UseSpecialFollowers   bool
}

// NotificationInbox structurally matches notifications.inbox@1.
type NotificationInbox interface {
	Notify(ctx context.Context, ev NoticeEvent) error
	EnqueueFanout(ctx context.Context, ev FanoutEvent) error
}

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

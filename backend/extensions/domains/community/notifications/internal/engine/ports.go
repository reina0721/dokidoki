// Package engine implements omnichannel notification filtering, folding orchestration,
// timezone DND evaluation, async buffered delivery with Quiesce draining, realtime push,
// Web Push/mobile push dispatch, subscription fanout, and multi-language email digests.
package engine

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations interface {
	BlockRelations(ctx context.Context, viewer, target string, targetUID int64) (blocked bool, byOther bool, hidden bool, err error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.
type InteractionPrivacy = struct {
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

// InteractionPrivacyReader structurally matches profiles.interaction-privacy@1.
type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

// UserPreferences structurally matches profiles.preferences@1.
type UserPreferences = struct {
	Locale        string
	Timezone      string
	UnitSystem    string
	ReducedMotion bool
	NoViewHistory bool
}

// ProfilePreferences structurally matches profiles.preferences@1.
type ProfilePreferences interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

// Following structurally matches relationships.following@1.
type Following interface {
	IsFollowing(ctx context.Context, followerAccountID, targetAccountID string) (bool, error)
}

// MutualChecker structurally matches relationships.mutual@1.
type MutualChecker interface {
	IsMutual(ctx context.Context, accountA, accountB string) (bool, error)
	FollowedSince(ctx context.Context, followerAccountID, targetAccountID string) (int64, bool, error)
}

// SpecialFollowers structurally matches relationships.special-followers@1.
type SpecialFollowers interface {
	ListSpecialFollowerIDs(ctx context.Context, targetAccountID string, afterFollowerID string, limit int) ([]string, error)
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

// MailMessage structurally matches mail.delivery@2 message input.
type MailMessage = struct{ Recipient, Subject, Text, HTML string }

// MailReceipt structurally matches mail.delivery@2 delivery receipt.
type MailReceipt = struct{ Stage string }

// MailDelivery structurally matches mail.delivery@2.
type MailDelivery interface {
	Deliver(context.Context, MailMessage) (MailReceipt, error)
}

// DigestRenderer renders localized HTML and plain-text email digests (injected by extension.go).
type DigestRenderer interface {
	RenderDigest(locale, timezone string, items []api.Notification) api.RenderedDigest
}

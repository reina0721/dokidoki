package api

import "context"

// RelationshipPrivacy exposes the persisted visibility settings used by
// the owner of follow and follower lists.
type RelationshipPrivacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}

// InteractionPrivacy is the unnamed struct alias exposed via profiles.interaction-privacy@1
// so sibling domains enforce fine-grained messaging, mention, timeline, download, watermark,
// and crawler indexing policies without cross-domain Go imports.
type InteractionPrivacy = struct {
	TimelineRange                string // "all", "6m", "3d"
	AllowDirectMessage           string // "everyone", "followers", "mutual", "none"
	AllowMention                 string // "everyone", "followers", "mutual", "none"
	DefaultOriginalImageDownload string // "allow", "followers", "deny"
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

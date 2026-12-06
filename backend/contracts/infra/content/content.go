// Package content defines lightweight cross-domain passive contribution protocols
// for polymorphic embeds, user-space aggregation, polymorphic comment targets,
// personal data export sources, and account anonymization hooks.
package content

import "context"

// EmbedRef identifies an internal platform entity referenced inside Moments or Articles.
type EmbedRef struct {
	Kind string
	ID   string
}

// EmbedCard is a compact viewer-filtered summary card for an embedded platform entity.
type EmbedCard struct {
	Kind       string
	ID         string
	Title      string
	Summary    string
	CoverURL   string
	AuthorUID  int64
	AuthorName string
	Available  bool
	Reason     string
}

// EmbedResolver is contributed by domain leaves (videos, moments, articles, collections)
// to slot "content.embed-resolvers@1".
type EmbedResolver struct {
	Kind         string
	BatchResolve func(ctx context.Context, viewerAccountID string, ids []string) (map[string]EmbedCard, error)
}

type EmbedSink interface {
	AddEmbedResolver(EmbedResolver) error
}

// WorkSummary is a cross-genre projection row for single-user space tabs and pinned works.
type WorkSummary struct {
	Kind            string
	ID              string
	ShortCode       string
	Title           string
	Summary         string
	CoverURL        string
	AuthorAccountID string
	AuthorUID       int64
	Visibility      string
	AgeRating       string
	YouthApproved   bool
	Popularity      int64
	CreatedAt       int64
	UpdatedAt       int64
}

type SpaceQuery struct {
	AuthorAccountID string
	ViewerAccountID string
	Query           string
	Sort            string // "latest" or "popular"
	MinCreatedAt    int64  // UnixMilli cutoff from owner's timelineRange privacy
	YouthOnly       bool
	Limit           int
	CursorTime      int64
	CursorID        string
}

// SpaceProvider is contributed by content domain leaves to slot "space.works@1".
type SpaceProvider struct {
	Kind         string
	ListWorks    func(ctx context.Context, q SpaceQuery) ([]WorkSummary, bool, error)
	CountWorks   func(ctx context.Context, q SpaceQuery) (int64, error)
	ResolveWorks func(ctx context.Context, viewerAccountID string, ids []string) (map[string]WorkSummary, error)
}

type SpaceSink interface {
	AddSpaceProvider(SpaceProvider) error
}

// CommentPolicy governs who may post comments on a specific work.
type CommentPolicy struct {
	Mode          string // "open", "followers_only", "followers_min_days", "pre_moderation", "closed"
	MinFollowDays int
}

// ResolvedTarget describes a commentable content entity across genres.
type ResolvedTarget struct {
	TargetType      string
	TargetID        string
	LegacyVideoID   int64
	OwnerAccountID  string
	OwnerUID        int64
	Accessible      bool
	DenyingReason   string
	Policy          CommentPolicy
	DurationSeconds float64
	ParagraphExists func(hash string) bool
}

// TargetResolver is contributed by content leaves to slot "comments.targets@1".
type TargetResolver struct {
	TargetType string
	Resolve    func(ctx context.Context, ref, viewerAccountID, unlockToken string) (ResolvedTarget, bool, error)
}

type TargetSink interface {
	AddTargetResolver(TargetResolver) error
}

// ExportSource is contributed by domain leaves to slot "dataexport.sources@1".
type ExportSource struct {
	ID       string
	Filename string
	Export   func(ctx context.Context, accountID string) ([]byte, error)
}

type ExportSink interface {
	AddExportSource(ExportSource) error
}

// CleanupHook is contributed by domain leaves to slot "accounts.cleanup@1"
// for cooling-off account anonymization and private-data removal.
type CleanupHook struct {
	ID               string
	AnonymizeAccount func(ctx context.Context, accountID string) error
}

type CleanupSink interface {
	AddCleanupHook(CleanupHook) error
}

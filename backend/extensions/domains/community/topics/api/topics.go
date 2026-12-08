// Package api defines pure domain models, constants, sentinel errors, the narrow
// cross-leaf topics.ensure@1 port, and the persistence contract for #Topic# entities,
// topic host governance, event progress timelines, and hot aggregated topic feeds.
package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	TopicStatusActive   = "active"
	TopicStatusArchived = "archived"

	// Asset purpose registered in domains.assets.
	PurposeTopicCover = "topic-cover"

	// Linkable work kinds across DokiDoki content domains.
	WorkKindVideo        = "video"
	WorkKindMoment       = "moment"
	WorkKindArticle      = "article"
	WorkKindCirclePost   = "circle_post"
	WorkKindQuestion     = "question"
	WorkKindAudio        = "audio"
	WorkKindIllustration = "illustration"
	WorkKindManga        = "manga"
	WorkKindPhoto        = "photo"
	WorkKindEntry        = "entry"
	WorkKindPoll         = "poll"
	WorkKindDebate       = "debate"

	// Listing and feed sort modes.
	TopicSortHot    = "hot"
	TopicSortWorks  = "works"
	TopicSortLatest = "latest"

	WorkSortHot    = "hot"
	WorkSortLatest = "latest"

	TimelineOrderAsc  = "asc"
	TimelineOrderDesc = "desc"
)

var (
	ErrTopicNotFound          = errors.New("topic not found")
	ErrTopicLocked            = errors.New("topic is locked")
	ErrTopicArchived          = errors.New("topic is archived")
	ErrHostNotFound           = errors.New("topic host not found")
	ErrHostLimitReached       = errors.New("topic host limit reached")
	ErrTimelineEventNotFound  = errors.New("topic timeline event not found")
	ErrTimelineLimitReached   = errors.New("topic timeline event limit reached")
	ErrWorkLinkNotFound       = errors.New("topic work link not found")
	ErrAssetOwnershipMismatch = errors.New("asset ownership mismatch")
	ErrInvalidTopicName       = errors.New("invalid topic name")
	ErrConflict               = errors.New("topic state conflict")
)

// TopicRef is an unnamed struct alias exposed via topics.ensure@1 so sibling
// content leaves (videos, moments, articles, circles) can auto-create and link
// #Topic# tags without importing domains/community/topics/api.
type TopicRef = struct {
	TopicID        string
	Name           string
	NormalizedName string
	Created        bool
}

// EnsureResult is an unnamed struct alias returned by topics.ensure@1 summarizing
// ensured topics and linked works without cross-leaf API imports.
type EnsureResult = struct {
	Topics      []TopicRef
	LinkedCount int
}

// Ensurer is the narrow cross-leaf port provided via topics.ensure@1.
type Ensurer interface {
	EnsureTopics(ctx context.Context, rawNames []string, creatorAccountID string, creatorUID int64) (EnsureResult, error)
	ExtractAndEnsure(ctx context.Context, text string, creatorAccountID string, creatorUID int64) (EnsureResult, error)
	EnsureAndLinkWork(ctx context.Context, rawNames []string, workKind, workID, authorAccountID string, authorUID int64, engagement int64, publishedAt int64) (EnsureResult, error)
}

// TopicHost records one assigned moderator/curator for a topic.
type TopicHost struct {
	AccountID           string
	UID                 int64
	AssignedByAccountID string
	AssignedAt          int64
}

// PinnedWorkRef identifies a curated pinned work inside a topic profile.
type PinnedWorkRef struct {
	WorkKind string
	WorkID   string
}

// Topic is the canonical domain model for a #Topic# entity.
type Topic struct {
	TopicID          string
	Name             string
	NormalizedName   string
	Summary          string
	Cover            string
	Category         string
	Status           string
	Locked           bool
	Hosts            []TopicHost
	PinnedWorks      []PinnedWorkRef
	CreatorAccountID string
	CreatorUID       int64
	WorkCount        int64
	TimelineCount    int64
	ViewCount        int64
	HotScore         float64
	LastActivityAt   int64
	CreatedAt        int64
	UpdatedAt        int64
}

// IsHost reports whether accountID is currently an assigned host of t.
func (t Topic) IsHost(accountID string) bool {
	if accountID == "" {
		return false
	}
	for _, h := range t.Hosts {
		if h.AccountID == accountID {
			return true
		}
	}
	return false
}

// TimelineEvent records one curated chronological milestone in a topic's event timeline.
type TimelineEvent struct {
	EventID         string
	TopicID         string
	Title           string
	Summary         string
	OccurredAt      int64
	SortOrder       int
	StageTag        string
	LinkedWorkKind  string
	LinkedWorkID    string
	SourceURL       string
	AuthorAccountID string
	AuthorUID       int64
	CreatedAt       int64
	UpdatedAt       int64
}

// TopicWorkLink binds one published cross-genre work to a topic with its decayed hotness.
type TopicWorkLink struct {
	TopicID         string
	WorkKind        string
	WorkID          string
	AuthorAccountID string
	AuthorUID       int64
	Engagement      int64
	HotScore        float64
	PublishedAt     int64
	CreatedAt       int64
	UpdatedAt       int64
}

// EnsureTopicInput creates a new topic or returns the existing topic matching NormalizedName.
type EnsureTopicInput struct {
	Name             string
	NormalizedName   string
	Summary          string
	Cover            string
	Category         string
	CreatorAccountID string
	CreatorUID       int64
	Now              int64
}

// UpdateTopicInput mutates profile fields on an existing topic.
type UpdateTopicInput struct {
	TopicID        string
	ActorAccountID string
	Summary        *string
	Cover          *string
	Category       *string
	PinnedWorks    []PinnedWorkRef
	PinnedWorksSet bool
	Locked         *bool
	Status         *string
	Now            int64
}

// ListTopicsQuery filters and paginates active topics.
type ListTopicsQuery struct {
	Query    string
	Category string
	Sort     string
	Page     int
	PageSize int
}

// AssignHostInput appoints a user as host of a topic.
type AssignHostInput struct {
	TopicID             string
	AccountID           string
	UID                 int64
	AssignedByAccountID string
	MaxHosts            int
	Now                 int64
}

// CreateTimelineEventInput appends a new event milestone to a topic timeline.
type CreateTimelineEventInput struct {
	TopicID         string
	Title           string
	Summary         string
	OccurredAt      int64
	SortOrder       int
	StageTag        string
	LinkedWorkKind  string
	LinkedWorkID    string
	SourceURL       string
	AuthorAccountID string
	AuthorUID       int64
	MaxEvents       int
	Now             int64
}

// UpdateTimelineEventInput partially updates a curated timeline milestone.
type UpdateTimelineEventInput struct {
	TopicID        string
	EventID        string
	Title          *string
	Summary        *string
	OccurredAt     *int64
	SortOrder      *int
	StageTag       *string
	LinkedWorkKind *string
	LinkedWorkID   *string
	SourceURL      *string
	Now            int64
}

// ListTimelineQuery lists milestones for a topic in ascending or descending order.
type ListTimelineQuery struct {
	TopicID  string
	Order    string
	StageTag string
	Page     int
	PageSize int
}

// AttachWorkInput links a published work to a topic and recalculates topic hotness.
type AttachWorkInput struct {
	TopicID         string
	WorkKind        string
	WorkID          string
	AuthorAccountID string
	AuthorUID       int64
	Engagement      int64
	PublishedAt     int64
	HotGravity      float64
	AllowLocked     bool
	Now             int64
}

// AttachWorkOutcome returns the persisted link, updated topic hotScore, and whether the link was newly created.
type AttachWorkOutcome struct {
	Link          TopicWorkLink
	TopicHotScore float64
	TopicWorks    int64
	Created       bool
}

// ListTopicWorksQuery queries works attached to a topic sorted by hotScore or recency.
type ListTopicWorksQuery struct {
	TopicID  string
	WorkKind string
	Sort     string
	Page     int
	PageSize int
}

// Store is the persistence contract owned by domains.topics.
type Store interface {
	Ensurer

	// Topics CRUD, lookup & discovery
	EnsureTopic(ctx context.Context, in EnsureTopicInput) (Topic, bool, error)
	GetTopic(ctx context.Context, topicRef string) (Topic, error)
	ListTopics(ctx context.Context, q ListTopicsQuery) ([]Topic, int64, error)
	UpdateTopic(ctx context.Context, in UpdateTopicInput) (Topic, error)
	ListTrendingTopics(ctx context.Context, category string, limit int) ([]Topic, error)

	// Host governance
	AssignHost(ctx context.Context, in AssignHostInput) (Topic, bool, error)
	RevokeHost(ctx context.Context, topicID string, uid int64, now int64) (Topic, error)

	// Event progress timeline curation
	ListTimelineEvents(ctx context.Context, q ListTimelineQuery) ([]TimelineEvent, int64, error)
	CreateTimelineEvent(ctx context.Context, in CreateTimelineEventInput) (TimelineEvent, error)
	UpdateTimelineEvent(ctx context.Context, in UpdateTimelineEventInput) (TimelineEvent, error)
	DeleteTimelineEvent(ctx context.Context, topicID, eventID string, now int64) error

	// Topic work links & hot aggregated feed
	AttachWork(ctx context.Context, in AttachWorkInput) (AttachWorkOutcome, error)
	ListTopicWorks(ctx context.Context, q ListTopicWorksQuery) ([]TopicWorkLink, int64, error)

	// Passive search fallback source
	SearchLocalTopics(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error)
}

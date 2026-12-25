// Package api defines the domain model, error codes, and public contracts for community moments.
package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	KindShort = "short"
	KindNote  = "note"

	MediaKindImage     = "image"
	MediaKindLivePhoto = "live_photo"

	AnchorKindUser     = "user"
	AnchorKindItem     = "item"
	AnchorKindLocation = "location"
	AnchorKindText     = "text"

	AttachKindVideo      = "video"
	AttachKindArticle    = "article"
	AttachKindMoment     = "moment"
	AttachKindCollection = "collection"
	AttachKindPOI        = "poi"

	RepostModeFast  = "fast"
	RepostModeQuote = "quote"

	VisibilityPublic        = "public"
	VisibilityFollowersOnly = "followers_only"
	VisibilityMutualOnly    = "mutual_only"
	VisibilityGroupsOnly    = "groups_only"
	VisibilityPrivate       = "private"
	VisibilitySponsorsOnly  = "sponsors_only"
	VisibilityVIPOnly       = "vip_only"
	VisibilityPaid          = "paid"

	StatusPublished = "published"
	StatusPending   = "pending"
	StatusRejected  = "rejected"
	StatusArchived  = "archived"

	CommentPolicyOpen             = "open"
	CommentPolicyFollowersOnly    = "followers_only"
	CommentPolicyFollowersMinDays = "followers_min_days"
	CommentPolicyPreModeration    = "pre_moderation"
	CommentPolicyClosed           = "closed"
)

var (
	ErrNotFound                = errors.New("moment not found")
	ErrForbidden               = errors.New("moment action forbidden")
	ErrAlreadyPublished        = errors.New("moment already published")
	ErrRepostTargetUnavailable = errors.New("repost target moment unavailable")
	ErrRepostForbidden         = errors.New("repost target cannot be reposted")
)

// MomentFeedItem is the unnamed struct alias exposed via moments.author-feed@1.0.0
// so sibling leaves such as community/feed consume moments without cross-leaf Go imports.
type MomentFeedItem = struct {
	MomentID        string
	AuthorAccountID string
	AuthorUID       int64
	Kind            string
	Title           string
	Body            string
	CoverURL        string
	MediaCount      int
	Visibility      string
	RepostCount     int64
	CommentCount    int64
	CreatedAt       int64
}

// MomentAuthorFeed is the cursor-paginated author feed port provided via moments.author-feed@1.0.0.
type MomentAuthorFeed interface {
	CursorByAuthors(ctx context.Context, viewerAccountID string, authorAccountIDs []string, beforeTime int64, beforeID string, limit int) ([]MomentFeedItem, bool, error)
}

type MediaAnchor struct {
	AnchorID  string
	X         float64
	Y         float64
	Kind      string
	TargetUID int64
	Label     string
	RefID     string
	Metadata  map[string]any
}

type MediaItem struct {
	MediaID        string
	Kind           string
	ImageKey       string
	MotionVideoKey string
	Width          int
	Height         int
	AspectRatio    float64
	BlurHash       string
	Anchors        []MediaAnchor
}

type POI struct {
	Name    string
	Address string
	Lat     float64
	Lng     float64
}

type Attachment struct {
	Kind  string
	RefID string
	POI   *POI
}

type RepostInfo struct {
	Mode           string
	ParentMomentID string
	RootMomentID   string
}

type CommentPolicy struct {
	Mode          string
	MinFollowDays int
}

type IPRegion struct {
	CountryCode string
	RegionName  string
}

type Moment struct {
	MomentID                    string
	AuthorAccountID             string
	AuthorUID                   int64
	Kind                        string
	Title                       string
	Body                        string
	Topics                      []string
	TagIDs                      []int64
	Media                       []MediaItem
	Attachments                 []Attachment
	Repost                      *RepostInfo
	Visibility                  string
	AllowedGroupIDs             []string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	Status                      string
	RejectReason                string
	AgeRating                   string
	YouthPoolApproved           bool
	CommentPolicy               CommentPolicy
	IPRegion                    *IPRegion
	RepostCount                 int64
	LikeCount                   int64
	CommentCount                int64
	CreatedAt                   int64
	UpdatedAt                   int64
	DeletedAt                   *int64
}

type CreateInput struct {
	AuthorAccountID             string
	AuthorUID                   int64
	Kind                        string
	Title                       string
	Body                        string
	Topics                      []string
	TagIDs                      []int64
	Media                       []MediaItem
	Attachments                 []Attachment
	Repost                      *RepostInfo
	Visibility                  string
	AllowedGroupIDs             []string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	Status                      string
	AgeRating                   string
	CommentPolicy               CommentPolicy
	IPRegion                    *IPRegion
	Now                         int64
}

type UpdateInput struct {
	MomentID                    string
	ActorAccountID              string
	Title                       *string
	Body                        *string
	Topics                      *[]string
	TagIDs                      *[]int64
	Media                       *[]MediaItem
	Attachments                 *[]Attachment
	Visibility                  *string
	AllowedGroupIDs             *[]string
	RequiredTierID              *string
	IsTrialPreview              *bool
	ContainsCommercialPromotion *bool
	DisclosureLabel             *string
	AgeRating                   *string
	CommentPolicy               *CommentPolicy
	Now                         int64
}

type PublicListQuery struct {
	Topic           string
	Kind            string
	YouthOnly       bool
	ExcludedAuthors []string
	ExcludedTagIDs  []int64
	BeforeTime      int64
	BeforeID        string
	HasCursor       bool
	Limit           int
}

type AdminListQuery struct {
	Status    string
	Kind      string
	AuthorUID int64
	Query     string
	Page      int
	PageSize  int
}

type ApproveInput struct {
	MomentID          string
	AgeRating         *string
	YouthPoolApproved *bool
	EditorID          string
	Now               int64
}

type RejectInput struct {
	MomentID string
	Reason   string
	EditorID string
	Now      int64
}

type LikeResult struct {
	Liked     bool
	LikeCount int64
}

// Store is the primary persistence port exposed via moments.store@1.0.0.
type Store interface {
	Create(ctx context.Context, in CreateInput) (Moment, error)
	Update(ctx context.Context, in UpdateInput) (Moment, error)
	Delete(ctx context.Context, momentID, actorAccountID string, isAdmin bool, now int64) error
	GetByID(ctx context.Context, momentID string) (Moment, bool, error)
	BatchGetByIDs(ctx context.Context, momentIDs []string) (map[string]Moment, error)
	ListPublic(ctx context.Context, q PublicListQuery) ([]Moment, bool, error)
	SetLike(ctx context.Context, momentID, viewerAccountID string, now int64) (LikeResult, error)
	RemoveLike(ctx context.Context, momentID, viewerAccountID string) (LikeResult, error)
	BatchViewerLikes(ctx context.Context, viewerAccountID string, momentIDs []string) (map[string]bool, error)
	ListPending(ctx context.Context, page, pageSize int) ([]Moment, int64, error)
	Approve(ctx context.Context, in ApproveInput) (Moment, error)
	Reject(ctx context.Context, in RejectInput) (Moment, error)
	ListSpaceWorks(ctx context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error)
	CountSpaceWorks(ctx context.Context, q content.SpaceQuery) (int64, error)
	ResolveSpaceWorks(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.WorkSummary, error)
	ListMomentsByTagIDs(ctx context.Context, q content.TagContentQuery) ([]Moment, bool, error)
	CountMomentsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error)
	ExportAccountData(ctx context.Context, accountID string) ([]byte, error)
	AnonymizeAccount(ctx context.Context, accountID string) error
}

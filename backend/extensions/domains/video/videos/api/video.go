package api

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	StatusDraft     = "draft"
	StatusPending   = "pending"
	StatusRejected  = "rejected"
	StatusScheduled = "scheduled"
	StatusPublished = "published"

	VisibilityPublic        = "public"
	VisibilityFollowersOnly = "followers_only"
	VisibilityUnlisted      = "unlisted"
	VisibilityPassword      = "password"
	VisibilityPrivate       = "private"
	VisibilitySponsorsOnly  = "sponsors_only"
	VisibilityVIPOnly       = "vip_only"
	VisibilityPaid          = "paid"

	FormatStandard      = "standard"
	FormatShortVertical = "short_vertical"
	FormatStory         = "story"

	CollaboratorPending  = "pending"
	CollaboratorAccepted = "accepted"
	CollaboratorDeclined = "declined"
	CollaboratorRevoked  = "revoked"

	CommentPolicyOpen             = "open"
	CommentPolicyFollowersOnly    = "followers_only"
	CommentPolicyFollowersMinDays = "followers_min_days"
	CommentPolicyPreModeration    = "pre_moderation"
	CommentPolicyClosed           = "closed"
)

var (
	ErrNotFound             = errors.New("video not found")
	ErrForbidden            = errors.New("video operation forbidden")
	ErrAlreadyPublished     = errors.New("video already published")
	ErrVideoIDTaken         = errors.New("video id already taken")
	ErrInvalidVideoID       = errors.New("invalid video id")
	ErrInvalidState         = errors.New("invalid video state transition")
	ErrInvalidInput         = errors.New("invalid video input")
	ErrPasswordRequired     = errors.New("video password unlock required")
	ErrInvalidPassword      = errors.New("invalid video password")
	ErrCollaboratorLimit    = errors.New("collaborator limit exceeded")
	ErrCollaboratorNotFound = errors.New("collaborator not found")
	ErrPartNotFound         = errors.New("video part not found")
	ErrBlocked              = errors.New("operation blocked by user block rules")
)

// ResolvedVideo is the unnamed struct alias exposed via videos.resolver@1 so
// votes, comments, danmaku, and favorites resolve {videoRef} without importing videos/api.
type ResolvedVideo = domain.ResolvedVideo

type Resolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

// VideoAccessInfo is the unnamed struct alias exposed via videos.access@1.0.0 so
// interactive, collections, and sibling leaves evaluate fine-grained video access
// without importing videos/api.
type VideoAccessInfo = domain.VideoAccessInfo

type VideoAccessReader interface {
	ResolveAccess(ctx context.Context, ref string) (VideoAccessInfo, bool, error)
	VerifyUnlockToken(ctx context.Context, videoUUID, token string) (bool, error)
}

// VideoCard is the unnamed struct alias exposed via videos.cards@1.
type VideoCard = domain.VideoCard

type Cards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

// StudioPartSource is the unnamed struct alias exposed via videos.studio@1
// so community/studio performs lossless stream replacement without importing videos/api.
type StudioPartSource = struct {
	PartID   int
	Title    string
	Link     string
	Duration float64
}

// StudioBatchPatch is the unnamed struct alias exposed via videos.studio@1
// so community/studio performs atomic batch manuscript updates without importing videos/api.
type StudioBatchPatch = struct {
	AddTags      []int64
	RemoveTags   []int64
	Partition    *string
	SubPartition *string
	Visibility   *string
}

// StudioPort is the narrow write port exposed via videos.studio@1.0.0.
type StudioPort interface {
	ReplaceStreamSource(ctx context.Context, videoUUID string, parts []StudioPartSource, now int64) (videoID int64, err error)
	BatchUpdate(ctx context.Context, authorAccountID string, videoUUIDs []string, patch StudioBatchPatch, now int64) (updatedCount int, err error)
}

type Chapter struct {
	Title        string
	StartSeconds float64
	EndSeconds   float64
}

type PartSegments struct {
	IntroStartSeconds *float64
	IntroEndSeconds   *float64
	OutroStartSeconds *float64
	OutroEndSeconds   *float64
}

type VideoPart struct {
	PartID   int
	Title    string
	Link     string
	Duration float64
	Chapters []Chapter
	Segments *PartSegments
}

type CommentPolicy struct {
	Mode          string
	MinFollowDays int
}

type IPRegion struct {
	CountryCode string
	RegionName  string
}

type Collaborator struct {
	AccountID   string
	UID         int64
	Role        string
	Status      string // "pending"|"accepted"|"declined"|"revoked"
	InvitedAt   int64
	RespondedAt int64
}

type Video struct {
	VideoUUID                     string
	VideoID                       int64
	ShortCode                     string
	Status                        string
	RejectReason                  string
	ScheduledPublishAt            int64
	Visibility                    string
	RequiredTierID                string
	IsTrialPreview                bool
	ContainsCommercialPromotion   bool
	DisclosureLabel               string
	HasPassword                   bool
	AgeRating                     string
	YouthPoolApproved             bool
	CommentPolicy                 CommentPolicy
	IPRegion                      *IPRegion
	Format                        string
	AspectWidth                   int
	AspectHeight                  int
	ExpiresAt                     int64
	StoryArchivedAt               int64
	Collaborators                 []Collaborator
	AcceptedParticipantAccountIDs []string
	AcceptedParticipantUIDs       []int64
	Title                         string
	Description                   string
	Cover                         string
	Category                      string
	Partition                     string
	SubPartition                  string
	Copyright                     string
	OriginalAuthor                string
	OriginalLink                  string
	Duration                      float64
	TagIDs                        []int64
	Parts                         []VideoPart
	AuthorAccountID               string
	AuthorUID                     int64
	WatchedCount                  int64
	UploadedAt                    int64
	UpdatedAt                     int64
}

type CreateDraftInput struct {
	AuthorAccountID             string
	AuthorUID                   int64
	SaveAsDraft                 bool
	ScheduledPublishAt          int64
	Visibility                  string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	Password                    string
	AgeRating                   string
	YouthPoolApproved           bool
	CommentPolicy               *CommentPolicy
	IPRegion                    *IPRegion
	Format                      string
	AspectWidth                 int
	AspectHeight                int
	ExpiresAt                   int64
	Title                       string
	Description                 string
	Cover                       string
	Category                    string
	Partition                   string
	SubPartition                string
	Copyright                   string
	OriginalAuthor              string
	OriginalLink                string
	Duration                    float64
	TagIDs                      []int64
	Parts                       []VideoPart
	Now                         int64
}

type UpdateVideoInput struct {
	VideoUUID                   string
	ActorAccountID              string
	Visibility                  *string
	RequiredTierID              *string
	IsTrialPreview              *bool
	ContainsCommercialPromotion *bool
	DisclosureLabel             *string
	Password                    *string
	AgeRating                   *string
	YouthPoolApproved           *bool
	CommentPolicy               *CommentPolicy
	Format                      *string
	AspectWidth                 *int
	AspectHeight                *int
	ExpiresAt                   *int64
	Title                       *string
	Description                 *string
	Cover                       *string
	Category                    *string
	Partition                   *string
	SubPartition                *string
	Copyright                   *string
	OriginalAuthor              *string
	OriginalLink                *string
	Duration                    *float64
	TagIDs                      *[]int64
	Parts                       *[]VideoPart
	Now                         int64
}

type ApproveInput struct {
	VideoUUID     string
	AssignVideoID *int64
	EditorID      string
	Now           int64
}

type RejectInput struct {
	VideoUUID string
	Reason    string
	EditorID  string
	Now       int64
}

type AdminListQuery struct {
	Status     string
	Visibility string
	Format     string
	Partition  string
	AgeRating  string
	AuthorUID  *int64
	Query      string
	SortBy     string
	SortOrder  string
	Page       int
	PageSize   int
}

type AdminUpdateInput struct {
	VideoUUID         string
	Status            *string
	RejectReason      *string
	Partition         *string
	SubPartition      *string
	Category          *string
	Visibility        *string
	AgeRating         *string
	YouthPoolApproved *bool
	CommentPolicy     *CommentPolicy
	EditorID          string
	Now               int64
}

type ListQuery struct {
	AuthorUID       *int64
	AuthorAccountID string
	TagIDs          []int64
	CandidateIDs   []int64
	BlockedAuthors []string
	BlockedTags    []int64
	Partition      string
	SubPartition   string
	Category       string
	Format         string
	YouthOnly      bool
	MinUploadedAt  int64
	Now            int64
	Page           int
	PageSize       int
	SortBy         string
	SortOrder      string
}

type ShortsCursorQuery struct {
	BlockedAuthors   []string
	BlockedTags      []int64
	YouthOnly        bool
	BeforeUploadedAt int64
	BeforeVideoID    int64
	HasCursor        bool
	Limit            int
}

type StoriesQuery struct {
	AuthorUID       *int64
	AuthorAccountID string
	IncludePrivate  bool
	IncludeFollow  bool
	BlockedAuthors []string
	BlockedTags    []int64
	YouthOnly      bool
	Now            int64
	Page           int
	PageSize       int
}

type UnlockResult struct {
	AccessToken string
	ExpiresAt   int64
}

type InviteCollaboratorInput struct {
	VideoUUID       string
	OwnerAccountID  string
	TargetAccountID string
	TargetUID       int64
	Role            string
	Now             int64
}

type CollaborationEntry struct {
	Video        Video
	Collaborator Collaborator
}

type UpdatePartChaptersInput struct {
	VideoRef       string
	PartID         int
	ActorAccountID string
	IsAdmin        bool
	Chapters       []Chapter
	Segments       *PartSegments
	Now            int64
}

type Store interface {
	CreateDraft(ctx context.Context, in CreateDraftInput) (Video, error)
	UpdateVideo(ctx context.Context, in UpdateVideoInput) (Video, error)
	SubmitDraft(ctx context.Context, videoUUID, actorAccountID string, now int64) (Video, error)
	SchedulePublish(ctx context.Context, videoUUID, actorAccountID string, scheduledPublishAt, now int64) (Video, error)
	CancelSchedule(ctx context.Context, videoUUID, actorAccountID string, now int64) (Video, error)
	ApproveDraft(ctx context.Context, in ApproveInput) (Video, error)
	RejectDraft(ctx context.Context, in RejectInput) (Video, error)
	DeleteByUUID(ctx context.Context, videoUUID, actorAccountID string, isAdmin bool, now int64) (int64, error)
	GetByRef(ctx context.Context, ref string, includePending bool) (Video, error)
	ListPublished(ctx context.Context, q ListQuery) ([]Video, int64, error)
	ListPending(ctx context.Context, page, pageSize int) ([]Video, int64, error)
	ListByAuthor(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]Video, int64, error)
	ListShortsCursor(ctx context.Context, q ShortsCursorQuery) ([]Video, bool, error)
	ListActiveStories(ctx context.Context, q StoriesQuery) ([]Video, int64, error)
	ListMyArchivedStories(ctx context.Context, authorAccountID string, now int64, page, pageSize int) ([]Video, int64, error)
	UnlockWithPassword(ctx context.Context, ref, password string, now int64) (UnlockResult, error)
	InviteCollaborator(ctx context.Context, in InviteCollaboratorInput) (Video, error)
	RemoveCollaborator(ctx context.Context, videoUUID, actorAccountID string, targetUID int64, now int64) (Video, error)
	ListMyCollaborations(ctx context.Context, accountID, status string, page, pageSize int) ([]CollaborationEntry, int64, error)
	RespondCollaboration(ctx context.Context, videoUUID, accountID string, uid int64, accept bool, now int64) (Video, error)
	UpdatePartChapters(ctx context.Context, in UpdatePartChaptersInput) (VideoPart, error)
	PublishDueScheduled(ctx context.Context, now int64) (int, error)
	ExpireDueStories(ctx context.Context, now int64) (int, error)
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
	ResolveAccess(ctx context.Context, ref string) (VideoAccessInfo, bool, error)
	VerifyUnlockToken(ctx context.Context, videoUUID, token string) (bool, error)
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
	ListWorksForSpace(ctx context.Context, q content.SpaceQuery, isFollower bool, now int64) ([]content.WorkSummary, bool, error)
	CountWorksForSpace(ctx context.Context, q content.SpaceQuery, isFollower bool, now int64) (int64, error)
	ResolveWorksForSpace(ctx context.Context, viewerAccountID string, ids []string, isFollowing func(context.Context, string) (bool, error), now int64) (map[string]content.WorkSummary, error)
	BatchResolveEmbeds(ctx context.Context, viewerAccountID string, ids []string, isFollowing func(context.Context, string) (bool, error), now int64) (map[string]content.EmbedCard, error)
	ListFeedVideos(ctx context.Context, q content.FeedQuery, now int64) ([]content.FeedItem, bool, error)
	SearchLocalVideos(ctx context.Context, q content.SearchFallbackQuery, now int64) ([]content.SearchItem, error)
	ListVideosByTagIDs(ctx context.Context, q content.TagContentQuery, now int64) ([]content.TagWorkItem, bool, error)
	CountVideosByTagIDs(ctx context.Context, tagIDs []int64, now int64) (int64, error)
	PublishFromStudio(ctx context.Context, authorAccountID, targetID string, payload []byte, now int64) (string, error)
	ExportAccountVideos(ctx context.Context, accountID string) ([]byte, error)
	CleanupAccountVideos(ctx context.Context, accountID string, now int64) error
}

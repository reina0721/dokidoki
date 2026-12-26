// Package api defines pure domain models, constants, sentinel errors, and the
// persistence port for interest circles, sub-flairs, structured posts, autonomous
// moderation, daily check-ins, and essence knowledge bases.
package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	CircleStatusPending  = "pending"
	CircleStatusActive   = "active"
	CircleStatusFrozen   = "frozen"
	CircleStatusRejected = "rejected"
	CircleStatusArchived = "archived"

	JoinModeOpen          = "open"
	JoinModeQuiz          = "quiz"
	JoinModeApplication   = "application"
	JoinModeInvitePrivate = "invite_private"

	RoleOwner     = "owner"
	RoleAdmin     = "admin"
	RoleModerator = "moderator"
	RoleMember    = "member"

	JoinRequestPending  = "pending"
	JoinRequestApproved = "approved"
	JoinRequestRejected = "rejected"

	FieldTypeText   = "text"
	FieldTypeNumber = "number"
	FieldTypeSelect = "select"
	FieldTypeURL    = "url"

	PostStatusActive  = "active"
	PostStatusPending = "pending"
	PostStatusRemoved = "removed"

	PostSortLastReplied = "last_replied"
	PostSortLatest      = "latest"
	PostSortHot         = "hot"

	CircleSortPopular = "popular"
	CircleSortLatest  = "latest"

	BanKindMute = "mute"
	BanKindBan  = "ban"

	ApprovalModeAuto   = "auto"
	ApprovalModeManual = "manual"

	ModActionPin         = "pin"
	ModActionUnpin       = "unpin"
	ModActionEssence     = "essence"
	ModActionUnessence   = "unessence"
	ModActionLock        = "lock"
	ModActionUnlock      = "unlock"
	ModActionRemovePost  = "remove_post"
	ModActionRestorePost = "restore_post"
	ModActionRoleChange  = "role_change"
	ModActionMute        = "mute"
	ModActionBan         = "ban"
	ModActionUnban       = "unban"
	ModActionJoinApprove = "join_approve"
	ModActionJoinReject  = "join_reject"
	ModActionAdminUpdate = "admin_update"

	// Asset purposes aligned with the library assets reservation registry.
	PurposeCircleIcon      = "group-cover"
	PurposeCircleBanner    = "profile-banner"
	PurposeCirclePostImage = "moment-image"
)

// RoleRank returns the strict authority order: owner(4) > admin(3) > moderator(2) > member(1).
func RoleRank(role string) int {
	switch role {
	case RoleOwner:
		return 4
	case RoleAdmin:
		return 3
	case RoleModerator:
		return 2
	case RoleMember:
		return 1
	default:
		return 0
	}
}

var (
	ErrCircleNotFound         = errors.New("circle not found")
	ErrCircleSlugTaken        = errors.New("circle slug already exists")
	ErrCircleNotActive        = errors.New("circle is not active")
	ErrCircleLimitReached     = errors.New("circle creation limit reached")
	ErrAlreadyReviewed        = errors.New("circle already reviewed")
	ErrForbidden              = errors.New("circle action forbidden")
	ErrNotMember              = errors.New("not a member of circle")
	ErrAlreadyMember          = errors.New("already a member of circle")
	ErrOwnerCannotLeave       = errors.New("circle owner cannot leave without transferring ownership")
	ErrMemberBanned           = errors.New("account is banned from circle")
	ErrMemberMuted            = errors.New("account is muted in circle")
	ErrBanNotFound            = errors.New("circle ban record not found")
	ErrJoinRequestNotFound    = errors.New("join request not found")
	ErrJoinRequestPending     = errors.New("pending join request already exists")
	ErrJoinRequestReviewed    = errors.New("join request already reviewed")
	ErrInvalidInvite          = errors.New("invalid or expired invite code")
	ErrFlairNotFound          = errors.New("circle flair not found")
	ErrFlairLimitReached      = errors.New("circle flair limit reached")
	ErrPostNotFound           = errors.New("circle post not found")
	ErrPostLocked             = errors.New("circle post is locked")
	ErrPostAlreadyRemoved     = errors.New("circle post already removed")
	ErrPostNotRemoved         = errors.New("circle post is not removed")
	ErrAssetOwnershipMismatch = errors.New("asset ownership mismatch")
	ErrConflict               = errors.New("circle state conflict")
)

// QuizQuestion defines one multiple-choice entrance question for joinMode="quiz".
type QuizQuestion struct {
	Prompt       string
	Options      []string
	CorrectIndex int
}

// RankTier defines one EXP threshold level and title in a circle's rank ladder.
type RankTier struct {
	Level  int
	Title  string
	MinExp int64
}

// Circle is the canonical domain model for an interest circle or Tieba-style forum.
type Circle struct {
	CircleID          string
	Slug              string
	Name              string
	Description       string
	Category          string
	Icon              string
	Banner            string
	Rules             string
	JoinMode          string
	QuizQuestions     []QuizQuestion
	QuizPassScore     int
	ApplicationPrompt string
	RankLadder        []RankTier
	Status            string
	RejectReason      string
	OwnerAccountID    string
	OwnerUID          int64
	MemberCount       int64
	PostCount         int64
	CreatedAt         int64
	UpdatedAt         int64
}

// Member represents one user's membership, autonomous governance role, and EXP standing in a circle.
type Member struct {
	CircleID       string
	AccountID      string
	UID            int64
	Role           string
	Exp            int64
	RankLevel      int
	RankTitle      string
	StreakDays     int
	TotalCheckins  int64
	LastCheckinDay string
	JoinedAt       int64
	UpdatedAt      int64
}

// MyCircleItem joins a circle summary with the viewer's membership record.
type MyCircleItem struct {
	Circle     Circle
	Membership Member
}

// JoinRequest tracks one user's application to join an application-mode circle.
type JoinRequest struct {
	RequestID         string
	CircleID          string
	AccountID         string
	UID               int64
	Message           string
	Status            string
	ReviewNote        string
	ReviewerAccountID string
	CreatedAt         int64
	ReviewedAt        int64
}

// Invite represents a single-use or bounded-use invitation token for invite-private circles.
type Invite struct {
	InviteID         string
	CircleID         string
	Code             string
	CreatorAccountID string
	CreatorUID       int64
	Note             string
	MaxUses          int
	UsedCount        int
	ExpiresAt        int64
	Revoked          bool
	CreatedAt        int64
}

// TemplateField defines one structured schema field attached to a circle sub-flair.
type TemplateField struct {
	Key      string
	Label    string
	Type     string
	Required bool
	Options  []string
	Pattern  string
}

// Flair represents a sub-category tag inside a circle with optional post template schema.
type Flair struct {
	FlairID        string
	CircleID       string
	Name           string
	Description    string
	Color          string
	SortOrder      int
	TemplateFields []TemplateField
	CreatedAt      int64
	UpdatedAt      int64
}

// IPRegion stores the coarse province/country region captured at post time.
type IPRegion struct {
	CountryCode string
	RegionName  string
}

// CirclePost is the canonical persisted representation of a forum post inside a circle.
type CirclePost struct {
	PostID          string
	CircleID        string
	FlairID         string
	AuthorAccountID string
	AuthorUID       int64
	Title           string
	Body            string
	TemplateValues  map[string]string
	MediaKeys       []string
	TagIDs          []int64
	Status          string
	Pinned          bool
	Essence         bool
	EssenceCategory string
	Locked          bool
	Flagged         bool
	ReplyCount      int64
	LikeCount       int64
	ViewCount       int64
	HotScore        float64
	IPRegion        *IPRegion
	LastRepliedAt   int64
	CreatedAt       int64
	UpdatedAt       int64
}

// CircleBan records a circle-local mute or ban targeting a specific account.
type CircleBan struct {
	BanID          string
	CircleID       string
	AccountID      string
	UID            int64
	Kind           string
	Reason         string
	ActorAccountID string
	ActorUID       int64
	ExpiresAt      int64
	CreatedAt      int64
}

// ModLog is an immutable public audit entry for an autonomous governance action in a circle.
type ModLog struct {
	LogID          string
	CircleID       string
	ActorAccountID string
	ActorUID       int64
	Action         string
	TargetType     string
	TargetID       string
	TargetUID      int64
	Reason         string
	Detail         string
	CreatedAt      int64
}

// CheckinRecord stores one calendar-day check-in receipt for idempotency and export.
type CheckinRecord struct {
	CircleID   string
	AccountID  string
	UID        int64
	DayKey     string
	ExpAwarded int64
	StreakDays int
	CreatedAt  int64
}

// CheckinOutcome captures the result of an idempotent daily check-in request.
type CheckinOutcome struct {
	CircleID         string
	AccountID        string
	DayKey           string
	AlreadyCheckedIn bool
	ExpAwarded       int64
	TotalExp         int64
	StreakDays       int
	TotalCheckins    int64
	RankLevel        int
	RankTitle        string
	Promoted         bool
	CheckedInAt      int64
}

// EssenceListing aggregates curated essence posts along with available flair/category filters.
type EssenceListing struct {
	Posts      []CirclePost
	Total      int64
	Categories []string
}

// ExportBundle carries personal data owned by an account for dataexport.sources@1.
type ExportBundle struct {
	Circles      []Circle
	Memberships  []Member
	Posts        []CirclePost
	JoinRequests []JoinRequest
	Checkins     []CheckinRecord
}

type CreateCircleInput struct {
	Slug              string
	Name              string
	Description       string
	Category          string
	Icon              string
	Banner            string
	Rules             string
	JoinMode          string
	QuizQuestions     []QuizQuestion
	QuizPassScore     int
	ApplicationPrompt string
	RankLadder        []RankTier
	Status            string
	OwnerAccountID    string
	OwnerUID          int64
	MaxCirclesPerUser int
	Now               int64
}

type UpdateCircleInput struct {
	CircleID          string
	ActorAccountID    string
	Name              *string
	Description       *string
	Category          *string
	Icon              *string
	Banner            *string
	Rules             *string
	JoinMode          *string
	QuizQuestions     []QuizQuestion
	QuizQuestionsSet  bool
	QuizPassScore     *int
	ApplicationPrompt *string
	Now               int64
}

type ListCirclesQuery struct {
	Category string
	Query    string
	Sort     string
	Page     int
	PageSize int
}

type AdminListCirclesQuery struct {
	Status   string
	Category string
	Query    string
	Page     int
	PageSize int
}

type AdminUpdateCircleInput struct {
	CircleID       string
	Status         *string
	RejectReason   *string
	OwnerAccountID *string
	OwnerUID       *int64
	ActorAccountID string
	ActorUID       int64
	Reason         string
	Now            int64
}

type CreateJoinRequestInput struct {
	CircleID  string
	AccountID string
	UID       int64
	Message   string
	Now       int64
}

type CreateInviteInput struct {
	CircleID         string
	CreatorAccountID string
	CreatorUID       int64
	Note             string
	MaxUses          int
	ExpiresAt        int64
	Now              int64
}

type CreateFlairInput struct {
	CircleID           string
	Name               string
	Description        string
	Color              string
	SortOrder          int
	TemplateFields     []TemplateField
	MaxFlairsPerCircle int
	Now                int64
}

type UpdateFlairInput struct {
	CircleID          string
	FlairID           string
	Name              *string
	Description       *string
	Color             *string
	SortOrder         *int
	TemplateFields    []TemplateField
	TemplateFieldsSet bool
	Now               int64
}

type CreatePostInput struct {
	CircleID        string
	FlairID         string
	AuthorAccountID string
	AuthorUID       int64
	Title           string
	Body            string
	TemplateValues  map[string]string
	MediaKeys       []string
	TagIDs          []int64
	Status          string
	Flagged         bool
	HotScore        float64
	IPRegion        *IPRegion
	Now             int64
}

type UpdatePostInput struct {
	PostID            string
	ActorAccountID    string
	FlairID           *string
	Title             *string
	Body              *string
	TemplateValues    map[string]string
	TemplateValuesSet bool
	MediaKeys         []string
	MediaKeysSet      bool
	TagIDs            []int64
	TagIDsSet         bool
	Flagged           *bool
	Now               int64
}

type ListPostsQuery struct {
	CircleID        string
	FlairID         string
	EssenceOnly     bool
	EssenceCategory string
	Query           string
	ExcludedAuthors []string
	ExcludedTagIDs  []int64
	Sort            string
	Page            int
	PageSize        int
}

type SpacePostsQuery struct {
	AuthorAccountID string
	Query           string
	Sort            string
	MinCreatedAt    int64
	Limit           int
	CursorTime      int64
	CursorID        string
}

type BanInput struct {
	CircleID       string
	TargetAccount  string
	TargetUID      int64
	Kind           string
	Reason         string
	ActorAccountID string
	ActorUID       int64
	ExpiresAt      int64
	Now            int64
}

type CheckinInput struct {
	CircleID           string
	AccountID          string
	UID                int64
	DayKey             string
	YesterdayKey       string
	BaseExp            int64
	StreakBonusExp     int64
	MaxStreakBonusDays int
	DefaultLadder      []RankTier
	Now                int64
}

type ModLogInput struct {
	CircleID       string
	ActorAccountID string
	ActorUID       int64
	Action         string
	TargetType     string
	TargetID       string
	TargetUID      int64
	Reason         string
	Detail         string
	Now            int64
}

// DirectoryStore exposes the circle authority check alongside local persistence.
type DirectoryStore interface {
	Store
	CheckCircleAdmin(ctx context.Context, circleID, accountID string) (active, admin bool, err error)
}

// VenueInspector exposes circle admission, flair template validation, batch cards,
// post count maintenance, and external mod-log recording for circles.venue@1.
type VenueInspector interface {
	InspectVenueAndValidateFlair(ctx context.Context, circleRef, actorAccountID, flairID string, rawValues map[string]string, now int64) (domain.CircleVenueAccess, error)
	BatchGetCircleCards(ctx context.Context, circleIDs []string) (map[string]domain.CircleVenueAccess, error)
	RecordExternalModLog(ctx context.Context, rec domain.CircleModAuditRecord) error
	IncrementPostCount(ctx context.Context, circleID string, delta int64, now int64) error
}

// Store is the persistence contract owned by domains.circles.
type Store interface {
	// Circles & site admin approval
	CreateCircle(ctx context.Context, in CreateCircleInput) (Circle, Member, error)
	GetCircle(ctx context.Context, circleID string) (Circle, error)
	BatchGetCircles(ctx context.Context, circleIDs []string) (map[string]Circle, error)
	ListCircles(ctx context.Context, q ListCirclesQuery) ([]Circle, int64, error)
	UpdateCircle(ctx context.Context, in UpdateCircleInput) (Circle, error)
	ListPendingCircles(ctx context.Context, page, pageSize int) ([]Circle, int64, error)
	ListAdminCircles(ctx context.Context, q AdminListCirclesQuery) ([]Circle, int64, error)
	AdminUpdateCircle(ctx context.Context, in AdminUpdateCircleInput) (Circle, error)
	ApproveCircle(ctx context.Context, circleID string, now int64) (Circle, error)
	RejectCircle(ctx context.Context, circleID, reason string, now int64) (Circle, error)

	// Membership, 4-mode admission, invites & roles
	GetMember(ctx context.Context, circleID, accountID string) (Member, bool, error)
	GetMemberByUID(ctx context.Context, circleID string, uid int64) (Member, bool, error)
	ListMyCircles(ctx context.Context, accountID string, page, pageSize int) ([]MyCircleItem, int64, error)
	JoinDirect(ctx context.Context, circleID, accountID string, uid int64, ladder []RankTier, now int64) (Member, error)
	RedeemInviteAndJoin(ctx context.Context, circleID, code, accountID string, uid int64, ladder []RankTier, now int64) (Member, error)
	LeaveCircle(ctx context.Context, circleID, accountID string, now int64) error
	CreateJoinRequest(ctx context.Context, in CreateJoinRequestInput) (JoinRequest, error)
	ListJoinRequests(ctx context.Context, circleID, status string, page, pageSize int) ([]JoinRequest, int64, error)
	ApproveJoinRequest(ctx context.Context, circleID, requestID, reviewerAccountID string, reviewerUID int64, note string, ladder []RankTier, now int64) (JoinRequest, Member, error)
	RejectJoinRequest(ctx context.Context, circleID, requestID, reviewerAccountID string, reviewerUID int64, note string, now int64) (JoinRequest, error)
	CreateInvite(ctx context.Context, in CreateInviteInput) (Invite, error)
	UpdateMemberRole(ctx context.Context, circleID string, targetUID int64, newRole, actorAccountID string, actorUID int64, reason string, now int64) (Member, error)

	// Flairs & Posts & Dual-Mode Listing
	CreateFlair(ctx context.Context, in CreateFlairInput) (Flair, error)
	GetFlair(ctx context.Context, circleID, flairID string) (Flair, error)
	ListFlairs(ctx context.Context, circleID string) ([]Flair, error)
	UpdateFlair(ctx context.Context, in UpdateFlairInput) (Flair, error)
	DeleteFlair(ctx context.Context, circleID, flairID string) error

	CreatePost(ctx context.Context, in CreatePostInput) (CirclePost, error)
	GetPost(ctx context.Context, postID string) (CirclePost, error)
	BatchGetPosts(ctx context.Context, postIDs []string) (map[string]CirclePost, error)
	ListPosts(ctx context.Context, q ListPostsQuery) ([]CirclePost, int64, error)
	ListEssence(ctx context.Context, q ListPostsQuery) (EssenceListing, error)
	UpdatePost(ctx context.Context, in UpdatePostInput) (CirclePost, error)
	DeletePostByAuthor(ctx context.Context, postID, actorAccountID string, now int64) error
	BumpLastReplied(ctx context.Context, postID string, replyDelta int64, repliedAt int64, hotGravity float64) (CirclePost, error)

	// Autonomous post moderation, circle-local bans & public mod logs
	SetPostPinned(ctx context.Context, postID string, pinned bool, actorAccountID string, actorUID int64, reason string, now int64) (CirclePost, error)
	SetPostEssence(ctx context.Context, postID string, essence bool, category, actorAccountID string, actorUID int64, reason string, now int64) (CirclePost, error)
	SetPostLocked(ctx context.Context, postID string, locked bool, actorAccountID string, actorUID int64, reason string, now int64) (CirclePost, error)
	RemovePostByModerator(ctx context.Context, postID, actorAccountID string, actorUID int64, reason string, now int64) error

	UpsertBan(ctx context.Context, in BanInput) (CircleBan, error)
	LiftBan(ctx context.Context, circleID string, targetUID int64, actorAccountID string, actorUID int64, reason string, now int64) error
	ListBans(ctx context.Context, circleID string, now int64, page, pageSize int) ([]CircleBan, int64, error)
	ActiveBan(ctx context.Context, circleID, accountID string, now int64) (CircleBan, bool, error)
	ListModLogs(ctx context.Context, circleID string, page, pageSize int) ([]ModLog, int64, error)

	// Daily check-in & rank title ladder
	CheckIn(ctx context.Context, in CheckinInput) (CheckinOutcome, error)
	SetRankLadder(ctx context.Context, circleID string, ladder []RankTier, now int64) ([]RankTier, error)

	// Cross-leaf passive contribution queries (M1) & M2-M5 hooks
	ListSpacePosts(ctx context.Context, q SpacePostsQuery) ([]CirclePost, bool, error)
	CountSpacePosts(ctx context.Context, q SpacePostsQuery) (int64, error)
	ListPostsByTagIDs(ctx context.Context, q content.TagContentQuery) ([]CirclePost, bool, error)
	CountPostsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error

	// M2-M5 clean integration hooks
	ListFeedPosts(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error)
	SearchLocalPosts(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error)
	ModerationSnapshot(ctx context.Context, postID string) (content.ModerationSnapshot, bool, error)
	ModerationRemove(ctx context.Context, postID, moderatorID, reason string) error
	ModerationRestore(ctx context.Context, postID, moderatorID, reason string) error
	FetchSyndication(ctx context.Context, circleRef string, limit int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error)
}

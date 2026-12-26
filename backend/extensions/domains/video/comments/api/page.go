package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	VoteUp   = "up"
	VoteDown = "down"

	ModerationApproved = "approved"
	ModerationPending  = "pending"
	ModerationRejected = "rejected"

	PolicyOpen             = "open"
	PolicyFollowersOnly    = "followers_only"
	PolicyFollowersMinDays = "followers_min_days"
	PolicyPreModeration    = "pre_moderation"
	PolicyClosed           = "closed"

	DefaultTargetType = "video"
)

var (
	ErrVideoNotFound          = errors.New("video not found")
	ErrTargetNotFound         = errors.New("comment target not found")
	ErrUnsupportedTargetType  = errors.New("unsupported comment target type")
	ErrTargetInaccessible     = errors.New("comment target is not accessible")
	ErrNotFound               = errors.New("comment not found")
	ErrForbidden              = errors.New("comment operation forbidden")
	ErrBlocked                = errors.New("commenting blocked by target author")
	ErrParentNotFound         = errors.New("parent comment not found")
	ErrInvalidParent          = errors.New("parent comment does not belong to target")
	ErrParentTombstoned       = errors.New("cannot reply to deleted comment")
	ErrParentNotApproved      = errors.New("cannot reply to unapproved comment")
	ErrNotRootComment         = errors.New("operation requires a root comment")
	ErrInvalidSticker         = errors.New("sticker is unknown or not entitled")
	ErrInvalidParagraphAnchor = errors.New("invalid paragraph anchor")
	ErrCommentsClosed         = errors.New("comments are closed for this work")
	ErrFollowersOnly          = errors.New("only followers may comment on this work")
	ErrFollowDurationRequired = errors.New("minimum follow duration required to comment")
	ErrNotPending             = errors.New("comment is not pending moderation")
	ErrCannotModerate         = errors.New("comment cannot be pinned or featured")
)

// FollowDurationError reports a followers_min_days policy rejection with the required day threshold.
type FollowDurationError struct {
	RequiredDays int
}

func (e *FollowDurationError) Error() string {
	return fmt.Sprintf("must follow author for at least %d days", e.RequiredDays)
}

func (e *FollowDurationError) Unwrap() error { return ErrFollowDurationRequired }

type Timestamp struct {
	Raw     string
	Seconds float64
	Offset  int
	Length  int
}

type IPRegion struct {
	CountryCode string
	RegionName  string
}

type OfficialBadge struct {
	Tier     string
	Title    string
	Category string
}

type EquippedDecorations struct {
	AvatarFrame   string
	SpaceBg       string
	CommentBubble string
	NicknameColor string
	FanBadge      string
}

type Comment struct {
	CommentID            string
	TargetType           string
	TargetID             string
	TargetOwnerAccountID string
	VideoUUID            string
	VideoID              int64
	Floor                int64
	RootCommentID        string
	ParentCommentID      string
	ReplyToAccountID     string
	ReplyToUID           int64
	ReplyToUsername      string
	ReplyToNickname      string
	ReplyCount           int64
	Tombstoned           bool
	HotScore             float64
	IsTargetAuthor       bool
	Pinned               bool
	Featured             bool
	AuthorLiked          bool
	AuthorReplied        bool
	AuthorAccountID      string
	AuthorUID            int64
	AuthorUsername       string
	AuthorNickname       string
	AuthorAvatar         string
	OfficialBadge        *OfficialBadge
	EquippedDecorations  *EquippedDecorations
	Text                 string
	Images               []string
	StickerID            string
	Timestamps           []Timestamp
	MentionAccountIDs    []string
	MentionUIDs          []int64
	ModerationStatus     string
	BlockID              string
	ParagraphHash        string
	QuoteExcerpt         string
	Sage                 bool
	IPRegion             *IPRegion
	Upvotes              int64
	Downvotes            int64
	ViewerVote           string
	PreviewReplies       []Comment
	CreatedAt            int64
	UpdatedAt            int64
}

type CreateInput struct {
	TargetType      string
	TargetRef       string
	VideoRef        string
	UnlockToken     string
	AuthorAccountID string
	AuthorUID       int64
	Text            string
	ParentCommentID string
	Images          []string
	StickerID       string
	MentionUIDs     []int64
	BlockID         string
	ParagraphHash   string
	QuoteExcerpt    string
	Sage            bool
	IPRegion        *IPRegion
	Now             int64
}

type ListQuery struct {
	TargetType         string
	TargetRef          string
	VideoRef           string
	UnlockToken        string
	ViewerAccountID    string
	Page               int
	PageSize           int
	SortBy             string
	SortOrder          string
	AuthorOnly         bool
	BlockID            string
	ParagraphHash      string
	ExcludeAnnotations bool
	PreviewReplies     int
}

type ReplyCursor struct {
	CreatedAt int64
	CommentID string
}

type ReplyListQuery struct {
	RootCommentID   string
	ViewerAccountID string
	UnlockToken     string
	AfterCreatedAt  int64
	AfterCommentID  string
	Limit           int
}

type ThreadResult struct {
	FocusCommentID string
	RootCommentID  string
	Comments       []Comment
}

type PendingListQuery struct {
	TargetType      string
	TargetRef       string
	UnlockToken     string
	ActorAccountID  string
	IsAdmin         bool
	Page            int
	PageSize        int
}

type AdminListQuery struct {
	Query             string
	TargetType        string
	TargetID          string
	AuthorUID         *int64
	Status            string // all|approved|pending|rejected
	IncludeTombstoned bool
	Page              int
	PageSize          int
}

type AdminBatchDeleteResult struct {
	RequestedCount int
	DeletedCount   int
	NotFoundIDs    []string
}

type ParagraphCountsResult struct {
	TargetType string
	TargetID   string
	Counts     map[string]int64
}

type VoteSummary struct {
	CommentID   string
	Upvotes     int64
	Downvotes   int64
	ViewerVote  string
	AuthorLiked bool
}

// TargetRegistry exposes sealed comments.targets@1 resolvers to domains.comments.store.
type TargetRegistry interface {
	Has(targetType string) bool
	Resolve(ctx context.Context, targetType, ref, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error)
}

type Store interface {
	Create(ctx context.Context, in CreateInput) (Comment, error)
	List(ctx context.Context, q ListQuery) ([]Comment, int64, error)
	Delete(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error
	Vote(ctx context.Context, commentID, accountID string, direction string, now int64) (VoteSummary, error)
	RemoveVote(ctx context.Context, commentID, accountID string) error

	ListReplies(ctx context.Context, q ReplyListQuery) ([]Comment, *ReplyCursor, bool, error)
	GetThread(ctx context.Context, commentID, viewerAccountID, unlockToken string) (ThreadResult, error)
	Pin(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (Comment, error)
	Unpin(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error
	Feature(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (Comment, error)
	Unfeature(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error
	ListPending(ctx context.Context, q PendingListQuery) ([]Comment, int64, error)
	Approve(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (Comment, error)
	Reject(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error
	ParagraphCounts(ctx context.Context, targetType, targetRef, viewerAccountID, unlockToken string) (ParagraphCountsResult, error)
	BlockCounts(ctx context.Context, targetType, targetRef, viewerAccountID, unlockToken string) (ParagraphCountsResult, error)
}

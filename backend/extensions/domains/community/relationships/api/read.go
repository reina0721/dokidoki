package api

import (
	"context"
	"errors"
)

const (
	RelationNormal  = "normal"
	RelationSpecial = "special"
	RelationWhisper = "whisper"

	MaxAliasRunes = 30
)

var (
	ErrTargetNotFound         = errors.New("target user not found")
	ErrCannotFollowSelf       = errors.New("cannot follow self")
	ErrPrivacyRestricted      = errors.New("relationship list is private")
	ErrBlocked                = errors.New("cannot follow blocked user")
	ErrFollowingLimitExceeded = errors.New("following limit exceeded")
	ErrInvalidRelationType    = errors.New("invalid follow relation type")
	ErrNotFollowing           = errors.New("not following target user")
	ErrSpecialLimitExceeded   = errors.New("special following limit exceeded")
	ErrWhisperLimitExceeded   = errors.New("whisper following limit exceeded")
	ErrInvalidAlias           = errors.New("invalid follow alias")
)

type MutualUnfollower interface {
	RemoveMutual(ctx context.Context, aAccountID, bAccountID string) error
}

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type FeedAuthors interface {
	FollowingAuthors(context.Context, string) ([]string, error)
}

type BatchFollower interface {
	BatchFollow(ctx context.Context, actorAccountID string, actorUID int64, targetAccountIDs []string) (int, error)
}

type MutualChecker interface {
	IsMutual(ctx context.Context, accountA, accountB string) (bool, error)
	FollowedSince(ctx context.Context, followerAccountID, targetAccountID string) (int64, bool, error)
}

// SpecialFollowers is the narrow read port (relationships.special-followers@1)
// for fanning out new-work alerts to a creator's special followers.
type SpecialFollowers interface {
	ListSpecialFollowerIDs(ctx context.Context, targetAccountID string, afterFollowerID string, limit int) ([]string, error)
}

// AliasReader is the narrow batch hydration port (relationships.aliases@1)
// for rendering viewer-specific private aliases in moments, comments, and feeds.
type AliasReader interface {
	BatchAliases(ctx context.Context, viewerAccountID string, targetAccountIDs []string) (map[string]string, error)
}

type FollowResult struct {
	TargetAccountID string
	TargetUID       int64
	RelationType    string
	Created         bool
	NotifyTarget    bool
}

type Stats struct {
	UID            int64
	FollowingCount int64
	FollowersCount int64
	IsFollowing    bool
	IsFollowedBy   bool
	RelationType   string
	IsMutual       bool
}

type RelationUser struct {
	AccountID    string
	UID          int64
	Username     string
	Nickname     string
	Avatar       string
	Signature    string
	FollowedAt   int64
	RelationType string
	Alias        string
	IsMutual     bool
}

type PageQuery struct {
	TargetUID       int64
	ViewerAccountID string
	Page            int
	PageSize        int
	RelationType    string
	IncludeWhisper  bool
}

type FriendsQuery struct {
	ViewerAccountID string
	Page            int
	PageSize        int
}

type AliasEntry struct {
	TargetAccountID string
	TargetUID       int64
	Username        string
	Nickname        string
	Avatar          string
	Signature       string
	Alias           string
	UpdatedAt       int64
}

type AliasListQuery struct {
	ViewerAccountID string
	Page            int
	PageSize        int
}

type MutualFollowsQuery struct {
	TargetUID       int64
	ViewerAccountID string
	Page            int
	PageSize        int
}

type MutualFollowsResult struct {
	TargetUID  int64
	TotalCount int64
	Users      []RelationUser
}

type RecommendedPerson struct {
	AccountID       string
	UID             int64
	Username        string
	Nickname        string
	Avatar          string
	Signature       string
	Score           float64
	CoFollowCount   int
	MutualCount     int
	SampleFollowers []RelationUser
}

type Store interface {
	Follow(ctx context.Context, actorAccountID string, targetUID int64, now int64) error
	FollowRelation(ctx context.Context, actorAccountID string, targetUID int64, relationType string, now int64) (FollowResult, error)
	SwitchRelationType(ctx context.Context, actorAccountID string, targetUID int64, relationType string, now int64) (FollowResult, error)
	Unfollow(ctx context.Context, actorAccountID string, targetUID int64) error
	RemoveFollower(ctx context.Context, actorAccountID string, followerUID int64) error
	Stats(ctx context.Context, targetUID int64, viewerAccountID string) (Stats, error)
	ListFollowing(ctx context.Context, q PageQuery) ([]RelationUser, int64, error)
	ListFollowers(ctx context.Context, q PageQuery) ([]RelationUser, int64, error)
	ListFriends(ctx context.Context, q FriendsQuery) ([]RelationUser, int64, error)
	SetAlias(ctx context.Context, actorAccountID string, targetUID int64, alias string, now int64) (AliasEntry, error)
	DeleteAlias(ctx context.Context, actorAccountID string, targetUID int64) error
	ListAliases(ctx context.Context, q AliasListQuery) ([]AliasEntry, int64, error)
	ListMutualFollows(ctx context.Context, q MutualFollowsQuery) (MutualFollowsResult, error)
	RecommendPeople(ctx context.Context, viewerAccountID string, limit int) ([]RecommendedPerson, error)
}

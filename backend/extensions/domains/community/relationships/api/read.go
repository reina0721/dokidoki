package api

import (
	"context"
	"errors"
)

var (
	ErrTargetNotFound         = errors.New("target user not found")
	ErrCannotFollowSelf       = errors.New("cannot follow self")
	ErrPrivacyRestricted      = errors.New("relationship list is private")
	ErrBlocked                = errors.New("cannot follow blocked user")
	ErrFollowingLimitExceeded = errors.New("following limit exceeded")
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

type Stats struct {
	UID            int64
	FollowingCount int64
	FollowersCount int64
	IsFollowing    bool
	IsFollowedBy   bool
}

type RelationUser struct {
	AccountID  string
	UID        int64
	Username   string
	Nickname   string
	Avatar     string
	Signature  string
	FollowedAt int64
}

type PageQuery struct {
	TargetUID       int64
	ViewerAccountID string
	Page            int
	PageSize        int
}

type Store interface {
	Follow(ctx context.Context, actorAccountID string, targetUID int64, now int64) error
	Unfollow(ctx context.Context, actorAccountID string, targetUID int64) error
	Stats(ctx context.Context, targetUID int64, viewerAccountID string) (Stats, error)
	ListFollowing(ctx context.Context, q PageQuery) ([]RelationUser, int64, error)
	ListFollowers(ctx context.Context, q PageQuery) ([]RelationUser, int64, error)
}

package api

import (
	"context"
	"errors"
)

const (
	KindUser     = "user"
	KindHideUser = "hide_user"
	KindTag      = "tag"
	KindKeyword  = "keyword"
	KindRegex    = "regex"
)

var (
	ErrNotFound        = errors.New("block rule not found")
	ErrAlreadyExists   = errors.New("block rule already exists")
	ErrQuotaExceeded   = errors.New("block rule quota exceeded")
	ErrCannotBlockSelf = errors.New("cannot block self")
	ErrTargetNotFound  = errors.New("block target not found")
)

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentPolicy interface {
	ForAccount(context.Context, string) (RuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

type CachedPolicy struct {
	Rules     RuleSet
	MatchText func(string) bool
}

type PolicyCache interface {
	Load(ctx context.Context, accountID string, load func(context.Context) (CachedPolicy, error)) (CachedPolicy, error)
	Invalidate(accountID string)
}

// Relations describes the current viewer's effective relationship with a target.
type Relations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type Rule struct {
	RuleID         string
	Kind           string
	Value          string
	TargetUID      int64
	TargetUsername string
	TargetNickname string
	TargetAvatar   string
	TagID          int64
	TagName        string
	CreatedAt      int64
}

type CreateRuleInput struct {
	ActorAccountID string
	ActorUID       int64
	Kind           string
	Value          string
	TargetUID      int64
	TagID          int64
	Now            int64
}

type ListQuery struct {
	ActorAccountID string
	Kind           string
	Page           int
	PageSize       int
}

type Store interface {
	Create(ctx context.Context, in CreateRuleInput) (Rule, error)
	Delete(ctx context.Context, actorAccountID, ruleID string) error
	List(ctx context.Context, q ListQuery) ([]Rule, int64, error)
}

// Package api defines the pure domain models, errors, and repository contract
// for polymorphic likes, multi-key emoji reactions, atomic coin tipping,
// one-click triple combo, and privacy-guarded reaction/coin history.
package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	TargetTypeVideo        = "video"
	TargetTypeMoment       = "moment"
	TargetTypeArticle      = "article"
	TargetTypeComment      = "comment"
	TargetTypeIllustration = "illustration"
	TargetTypePost         = "post"
	TargetTypeAnswer       = "answer"
	TargetTypePodcast      = "podcast"
	TargetTypeEntry        = "entry"
	TargetTypeManga        = "manga"
	TargetTypePhoto        = "photo"
	TargetTypeQuestion     = "question"
	TargetTypePoll         = "poll"
	TargetTypeDebate       = "debate"
)

const (
	ReactionLike     = "like"
	ReactionLove     = "love"
	ReactionHaha     = "haha"
	ReactionWow      = "wow"
	ReactionSad      = "sad"
	ReactionAngry    = "angry"
	ReactionFire     = "fire"
	ReactionClap     = "clap"
	ReactionStar     = "star"
	ReactionRocket   = "rocket"
	ReactionHeart    = "heart"
	ReactionCry      = "cry"
	ReactionParty    = "party"
	ReactionThinking = "thinking"
	Reaction100      = "100"
	ReactionSparkles = "sparkles"
)

const (
	LedgerKindTipDebit   = "tip_debit"
	LedgerKindDailyGrant = "daily_grant"
	LedgerKindAdminGrant = "admin_grant"
)

const (
	MaxCoinsPerTarget     int64 = 2
	MinTipCoins           int64 = 1
	MaxTipCoins           int64 = 2
	DailyGrantCoins       int64 = 1
	MinAdminGrantCoins    int64 = 1
	MaxAdminGrantCoins    int64 = 10000
	CreatorExpPerCoin     int64 = 10
	RevenueWeightPerCoin  int64 = 1
	DefaultTripleCoins    int64 = 1
	MaxTargetRefRunes           = 128
	MaxGrantReasonRunes         = 200
)

var (
	ErrInvalidTargetType           = errors.New("invalid reaction target type")
	ErrInvalidTargetRef            = errors.New("invalid reaction target reference")
	ErrInvalidReactionKey          = errors.New("invalid reaction key")
	ErrInvalidCoinAmount           = errors.New("invalid coin amount")
	ErrTargetNotFound              = errors.New("reaction target not found")
	ErrUserNotFound                = errors.New("user not found")
	ErrCannotCoinOwnWork           = errors.New("cannot coin own work")
	ErrCoinLimitReached            = errors.New("per-target coin limit reached")
	ErrInsufficientCoins           = errors.New("insufficient coin balance")
	ErrBlocked                     = errors.New("operation blocked by user block settings")
	ErrPrivacyRestricted           = errors.New("reaction or coin history is restricted by privacy settings")
	ErrAccountDirectoryUnavailable = errors.New("account directory unavailable")
)

// ValidTargetType reports whether t is a supported polymorphic reaction target genre.
func ValidTargetType(t string) bool {
	switch t {
	case TargetTypeVideo,
		TargetTypeMoment,
		TargetTypeArticle,
		TargetTypeComment,
		TargetTypeIllustration,
		TargetTypePost,
		TargetTypeAnswer,
		TargetTypePodcast,
		TargetTypeEntry,
		TargetTypeManga,
		TargetTypePhoto,
		TargetTypeQuestion,
		TargetTypePoll,
		TargetTypeDebate:
		return true
	default:
		return false
	}
}

// ValidReactionKey reports whether k is an allowed emoji/like reaction key.
func ValidReactionKey(k string) bool {
	switch k {
	case ReactionLike,
		ReactionLove,
		ReactionHaha,
		ReactionWow,
		ReactionSad,
		ReactionAngry,
		ReactionFire,
		ReactionClap,
		ReactionStar,
		ReactionRocket,
		ReactionHeart,
		ReactionCry,
		ReactionParty,
		ReactionThinking,
		Reaction100,
		ReactionSparkles:
		return true
	default:
		return false
	}
}

// ReactionSummary captures pre-aggregated counts and current viewer state for a target.
type ReactionSummary struct {
	TargetType      string
	TargetID        string
	LikeCount       int64
	TotalReactions  int64
	Counts          map[string]int64
	CoinCount       int64
	ViewerReactions []string
	ViewerLiked     bool
	ViewerCoins     int64
}

// ReactionMutationInput specifies adding or removing one reaction on a target.
type ReactionMutationInput struct {
	TargetType     string
	TargetRef      string
	ReactionKey    string
	ActorAccountID string
	ActorUID       int64
	Now            int64
}

// ReactionMutationResult reports the outcome of a reaction toggle and fresh summary.
type ReactionMutationResult struct {
	Changed bool
	Summary ReactionSummary
}

// CoinWallet captures a user's virtual coin balance, lifetime flows, and creator accrual.
type CoinWallet struct {
	AccountID              string
	UID                    int64
	Balance                int64
	TotalEarned            int64
	TotalSpent             int64
	CreatorExp             int64
	CreatorRevenueWeight   int64
	LastDailyGrantDate     string
	DailyGrantClaimedToday bool
	UpdatedAt              int64
}

// DailyGrantResult reports the idempotent outcome of claiming the daily coin grant.
type DailyGrantResult struct {
	Granted   bool
	Amount    int64
	Balance   int64
	GrantDate string
}

// AdminGrantInput specifies an administrative coin credit to a target user.
type AdminGrantInput struct {
	TargetUID      int64
	Amount         int64
	Reason         string
	AdminAccountID string
	Now            int64
}

// AdminGrantResult reports the credited user's updated wallet and ledger reference.
type AdminGrantResult struct {
	AccountID     string
	UID           int64
	Amount        int64
	Balance       int64
	TotalEarned   int64
	LedgerEntryID string
	Reason        string
	GrantedAt     int64
}

// TipCoinsInput specifies an atomic coin tip against a polymorphic target.
type TipCoinsInput struct {
	TargetType     string
	TargetRef      string
	Amount         int64
	ActorAccountID string
	ActorUID       int64
	Now            int64
}

// TipCoinsResult reports the coin tip transaction result and updated summary.
type TipCoinsResult struct {
	TargetType           string
	TargetID             string
	Amount               int64
	TotalCoinsGiven      int64
	Balance              int64
	CreatorExpAdded      int64
	RevenueWeightAdded   int64
	LedgerEntryID        string
	Summary              ReactionSummary
}

// TripleInput specifies an idempotent one-click triple combo (Like + Coin + Default Favorite).
type TripleInput struct {
	TargetType     string
	TargetRef      string
	Coins          int64
	ActorAccountID string
	ActorUID       int64
	Now            int64
}

// TripleResult reports the coordinated idempotent outcome of a one-click triple combo.
type TripleResult struct {
	Liked           bool
	LikeAdded       bool
	Coined          bool
	CoinsAdded      int64
	TotalCoinsGiven int64
	Balance         int64
	Favorited       bool
	FavoriteID      int64
	FavoriteAdded   bool
	Summary         ReactionSummary
}

// LikedWorkItem represents one paginated entry in a user's liked works list.
type LikedWorkItem struct {
	TargetType string
	TargetID   string
	LikedAt    int64
	Work       *content.WorkSummary
}

// CoinHistoryItem represents one paginated entry in a user's recent coin history.
type CoinHistoryItem struct {
	TargetType         string
	TargetID           string
	RecipientAccountID string
	RecipientUID       int64
	Amount             int64
	FirstCoinedAt      int64
	LastCoinedAt       int64
	Work               *content.WorkSummary
}

// SelfHistoryQuery filters and paginates the authenticated user's own likes or coin history.
type SelfHistoryQuery struct {
	AccountID  string
	TargetType string
	Page       int
	PageSize   int
}

// PublicHistoryQuery filters and paginates a user's likes or coin history for a viewer.
type PublicHistoryQuery struct {
	TargetUID       int64
	ViewerAccountID string
	TargetType      string
	Page            int
	PageSize        int
}

// Store is the narrow persistence and business contract provided as reactions.store@1.0.0.
type Store interface {
	GetSummary(ctx context.Context, targetType, targetRef, viewerAccountID string) (ReactionSummary, error)
	AddReaction(ctx context.Context, in ReactionMutationInput) (ReactionMutationResult, error)
	RemoveReaction(ctx context.Context, in ReactionMutationInput) (ReactionMutationResult, error)
	TipCoins(ctx context.Context, in TipCoinsInput) (TipCoinsResult, error)
	Triple(ctx context.Context, in TripleInput) (TripleResult, error)
	GetWallet(ctx context.Context, accountID string, uid int64, now int64) (CoinWallet, error)
	GetWalletByUID(ctx context.Context, targetUID int64, now int64) (CoinWallet, error)
	ClaimDailyGrant(ctx context.Context, accountID string, uid int64, now int64) (DailyGrantResult, error)
	AdminGrantCoins(ctx context.Context, in AdminGrantInput) (AdminGrantResult, error)
	ListMyLikes(ctx context.Context, q SelfHistoryQuery) ([]LikedWorkItem, int64, error)
	ListUserLikes(ctx context.Context, q PublicHistoryQuery) ([]LikedWorkItem, int64, error)
	ListMyCoinHistory(ctx context.Context, q SelfHistoryQuery) ([]CoinHistoryItem, int64, error)
	ListUserCoinHistory(ctx context.Context, q PublicHistoryQuery) ([]CoinHistoryItem, int64, error)
	ExportAccountData(ctx context.Context, accountID string) ([]byte, error)
	AnonymizeAccount(ctx context.Context, accountID string) error
}

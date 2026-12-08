package store

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
)

const (
	summaryCacheName       = "reactions-summary"
	summaryCacheTTL        = 5 * time.Second
	summaryCacheMaxEntries = 8192
	maxTxDupRetries        = 4
)

// ResolvedVideo structurally matches videos.resolver@1.0.0 without cross-leaf imports.
type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

// VideoResolver structurally matches videos.resolver@1.0.0.
type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

// WorkLookup structurally matches space.work-lookup@1.0.0.
type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

// AccountSummary structurally matches accounts.directory@1.0.0.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.0.0.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// PrivacyReader structurally matches profiles.relationship-privacy@1.0.0.
type PrivacyReader interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}

// FollowingReader structurally matches relationships.following@1.0.0.
type FollowingReader interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

// BlockRelations structurally matches blocking.relations@1.0.0.
type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// DefaultVideoFavoriter structurally matches favorites.default-video@1.0.0.
type DefaultVideoFavoriter interface {
	AddVideoToDefault(ctx context.Context, ownerAccountID string, ownerUID int64, videoRef string, now int64) (favoriteID int64, added bool, err error)
}

// CoinTransferInput structurally matches growth.coins@1.0.0 without cross-leaf imports.
type CoinTransferInput = struct {
	AccountID      string
	Counterparty   string
	Amount         int64
	Reason         string
	RefKind        string
	RefID          string
	IdempotencyKey string
	Now            int64
}

// CoinTransferResult structurally matches growth.coins@1.0.0 without cross-leaf imports.
type CoinTransferResult = struct {
	EntryID      string
	TxID         string
	BalanceAfter int64
	Idempotent   bool
}

// CoinBalance structurally matches growth.coins@1.0.0 without cross-leaf imports.
type CoinBalance = struct {
	AccountID     string
	Balance       int64
	TotalCredited int64
	TotalDebited  int64
	Version       int64
	UpdatedAt     int64
}

// CoinLedger structurally matches growth.coins@1.0.0.
type CoinLedger interface {
	Credit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	Debit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	GetBalance(ctx context.Context, accountID string) (CoinBalance, error)
}

// Dependencies collects all optional sibling and platform capabilities for ReactionStore.
type Dependencies struct {
	Videos    VideoResolver
	Works     WorkLookup
	Accounts  AccountDirectory
	Privacy   PrivacyReader
	Following FollowingReader
	Blocking  BlockRelations
	Favorites DefaultVideoFavoriter
	Coins     CoinLedger
	HotCache  hotcache.Factory
	Clock     clock.Source
}

// ReactionStore implements api.Store backed by datastore collections owned by domains.reactions.
type ReactionStore struct {
	Store        datastore.Store
	Videos       VideoResolver
	Works        WorkLookup
	Accounts     AccountDirectory
	Privacy      PrivacyReader
	Following    FollowingReader
	Blocking     BlockRelations
	Favorites    DefaultVideoFavoriter
	Coins        CoinLedger
	Clock        clock.Source
	summaryCache hotcache.Namespace
}

// New constructs a ReactionStore and initializes its optional bounded summary cache namespace.
func New(ds datastore.Store, deps Dependencies) (*ReactionStore, error) {
	var ns hotcache.Namespace
	if deps.HotCache != nil {
		var err error
		ns, err = deps.HotCache.Namespace(hotcache.Spec{
			Name:       summaryCacheName,
			MaxEntries: summaryCacheMaxEntries,
			DefaultTTL: summaryCacheTTL,
		})
		if err != nil {
			return nil, err
		}
	}
	return &ReactionStore{
		Store:        ds,
		Videos:       deps.Videos,
		Works:        deps.Works,
		Accounts:     deps.Accounts,
		Privacy:      deps.Privacy,
		Following:    deps.Following,
		Blocking:     deps.Blocking,
		Favorites:    deps.Favorites,
		Coins:        deps.Coins,
		Clock:        deps.Clock,
		summaryCache: ns,
	}, nil
}

type reactionDoc struct {
	TargetType  string `store:"targetType"`
	TargetID    string `store:"targetId"`
	AccountID   string `store:"accountId"`
	UID         int64  `store:"uid"`
	ReactionKey string `store:"reactionKey"`
	CreatedAt   int64  `store:"createdAt"`
}

type reactionCountDoc struct {
	ID             string           `store:"_id"`
	TargetType     string           `store:"targetType"`
	TargetID       string           `store:"targetId"`
	LikeCount      int64            `store:"likeCount"`
	TotalReactions int64            `store:"totalReactions"`
	Counts         map[string]int64 `store:"counts"`
	CoinCount      int64            `store:"coinCount"`
	UpdatedAt      int64            `store:"updatedAt"`
}

type coinWalletDoc struct {
	ID                   string `store:"_id"`
	AccountID            string `store:"accountId"`
	UID                  int64  `store:"uid"`
	Balance              int64  `store:"balance"`
	TotalEarned          int64  `store:"totalEarned"`
	TotalSpent           int64  `store:"totalSpent"`
	CreatorExp           int64  `store:"creatorExp"`
	CreatorRevenueWeight int64  `store:"creatorRevenueWeight"`
	LastDailyGrantDate   string `store:"lastDailyGrantDate"`
	UpdatedAt            int64  `store:"updatedAt"`
}

type coinGiftDoc struct {
	AccountID          string `store:"accountId"`
	UID                int64  `store:"uid"`
	TargetType         string `store:"targetType"`
	TargetID           string `store:"targetId"`
	RecipientAccountID string `store:"recipientAccountId,omitempty"`
	RecipientUID       int64  `store:"recipientUid,omitempty"`
	Amount             int64  `store:"amount"`
	FirstCoinedAt      int64  `store:"firstCoinedAt"`
	LastCoinedAt       int64  `store:"lastCoinedAt"`
}

type coinLedgerDoc struct {
	EntryID               string `store:"entryId"`
	AccountID             string `store:"accountId"`
	UID                   int64  `store:"uid"`
	Kind                  string `store:"kind"`
	Delta                 int64  `store:"delta"`
	BalanceAfter          int64  `store:"balanceAfter"`
	TargetType            string `store:"targetType,omitempty"`
	TargetID              string `store:"targetId,omitempty"`
	CounterpartyAccountID string `store:"counterpartyAccountId,omitempty"`
	Reason                string `store:"reason,omitempty"`
	CreatedAt             int64  `store:"createdAt"`
}

type resolvedTarget struct {
	Type           string
	ID             string
	OwnerAccountID string
	OwnerUID       int64
	VideoRef       string
}

func (s *ReactionStore) col(name string) (datastore.Collection, error) {
	if s.Store == nil {
		return nil, errors.New("reactions datastore unavailable")
	}
	return s.Store.Collection(name), nil
}

func (s *ReactionStore) detachTx(ctx context.Context) context.Context {
	if s.Store != nil {
		return s.Store.DetachTx(ctx)
	}
	return ctx
}

func (s *ReactionStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *ReactionStore) withTxRetry(ctx context.Context, fn func(context.Context) error) error {
	var err error
	for range maxTxDupRetries {
		err = s.withTx(ctx, fn)
		if err == nil || !errors.Is(err, datastore.ErrDuplicateKey) {
			return err
		}
	}
	return err
}

func (s *ReactionStore) nowMilli(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func utcDateString(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02")
}

func countDocID(targetType, targetID string) string {
	return targetType + ":" + targetID
}

func (s *ReactionStore) invalidateSummary(targetType, targetID string) {
	if s.summaryCache != nil {
		s.summaryCache.Delete(countDocID(targetType, targetID))
	}
}

func normalizeTarget(targetType, targetRef string) (string, string, error) {
	t := strings.ToLower(strings.TrimSpace(targetType))
	if !api.ValidTargetType(t) {
		return "", "", api.ErrInvalidTargetType
	}
	ref := strings.TrimSpace(targetRef)
	if ref == "" || utf8.RuneCountInString(ref) > api.MaxTargetRefRunes {
		return "", "", api.ErrInvalidTargetRef
	}
	for _, r := range ref {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", "", api.ErrInvalidTargetRef
		}
	}
	return t, ref, nil
}

func normalizeReactionKey(key string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	if !api.ValidReactionKey(k) {
		return "", api.ErrInvalidReactionKey
	}
	return k, nil
}

func (s *ReactionStore) resolveTarget(ctx context.Context, targetType, targetRef, viewerAccountID string) (resolvedTarget, error) {
	t, ref, err := normalizeTarget(targetType, targetRef)
	if err != nil {
		return resolvedTarget{}, err
	}
	detached := s.detachTx(ctx)
	if t == api.TargetTypeVideo && s.Videos != nil {
		rv, found, resolveErr := s.Videos.Resolve(detached, ref)
		if resolveErr != nil {
			return resolvedTarget{}, resolveErr
		}
		if !found || !rv.Published || strings.TrimSpace(rv.VideoUUID) == "" {
			return resolvedTarget{}, api.ErrTargetNotFound
		}
		return resolvedTarget{
			Type:           t,
			ID:             rv.VideoUUID,
			OwnerAccountID: rv.AuthorAccountID,
			OwnerUID:       rv.AuthorUID,
			VideoRef:       rv.VideoUUID,
		}, nil
	}
	if s.Works != nil {
		summary, found, workErr := s.Works.ResolveWork(detached, viewerAccountID, t, ref)
		if workErr != nil {
			return resolvedTarget{}, workErr
		}
		if found {
			id := strings.TrimSpace(summary.ID)
			if id == "" {
				id = ref
			}
			return resolvedTarget{
				Type:           t,
				ID:             id,
				OwnerAccountID: summary.AuthorAccountID,
				OwnerUID:       summary.AuthorUID,
				VideoRef:       id,
			}, nil
		}
	}
	return resolvedTarget{
		Type:     t,
		ID:       ref,
		VideoRef: ref,
	}, nil
}

func (s *ReactionStore) checkBlocked(ctx context.Context, actorAccountID, ownerAccountID string, ownerUID int64) error {
	if s.Blocking == nil || actorAccountID == "" || ownerAccountID == "" || actorAccountID == ownerAccountID {
		return nil
	}
	blocked, byOther, _, err := s.Blocking.BlockRelations(s.detachTx(ctx), actorAccountID, ownerAccountID, ownerUID)
	if err != nil {
		return err
	}
	if blocked || byOther {
		return api.ErrBlocked
	}
	return nil
}

func (s *ReactionStore) checkHistoryAccess(ctx context.Context, targetAccountID string, targetUID int64, viewerAccountID, privacyKey string) error {
	if viewerAccountID == targetAccountID {
		return nil
	}
	detached := s.detachTx(ctx)
	if s.Blocking != nil && viewerAccountID != "" {
		blocked, byOther, _, err := s.Blocking.BlockRelations(detached, viewerAccountID, targetAccountID, targetUID)
		if err != nil {
			return err
		}
		if blocked || byOther {
			return api.ErrPrivacyRestricted
		}
	}
	if s.Privacy == nil {
		return nil
	}
	entries, err := s.Privacy.RelationshipPrivacy(detached, targetAccountID)
	if err != nil {
		var absent interface{ PrivacySettingsAbsent() bool }
		if errors.As(err, &absent) && absent.PrivacySettingsAbsent() {
			return nil
		}
		return err
	}
	vis := "public"
	for _, e := range entries {
		if e.Key == privacyKey && e.Visibility != "" {
			vis = e.Visibility
			break
		}
	}
	switch vis {
	case "public", "":
		return nil
	case "private":
		return api.ErrPrivacyRestricted
	case "followers":
		if viewerAccountID == "" || s.Following == nil {
			return api.ErrPrivacyRestricted
		}
		ok, followErr := s.Following.IsFollowing(detached, viewerAccountID, targetAccountID)
		if followErr != nil {
			return followErr
		}
		if !ok {
			return api.ErrPrivacyRestricted
		}
		return nil
	default:
		return nil
	}
}

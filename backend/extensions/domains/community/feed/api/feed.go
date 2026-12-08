// Package api defines pure domain models, canonical feed kind normalization,
// and persistence/fanout contracts owned by domains.feed.
package api

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	KindAll          = "all"
	KindVideo        = "video"
	KindMoment       = "moment"
	KindArticle      = "article"
	KindPost         = "post"
	KindRepost       = "repost"
	KindLive         = "live"
	KindAnswer       = "answer"
	KindIllustration = "illustration"
	KindManga        = "manga"
	KindPhoto        = "photo"
	KindQuestion     = "question"
	KindEntry        = "entry"

	ModePushEnqueued  = "push_enqueued"
	ModePushDirect    = "push_direct"
	ModePullCelebrity = "pull_celebrity"
	ModeNoop          = "noop"

	JobKindFanoutWrite = "feed.fanout-write"
)

var (
	ErrInvalidKind = errors.New("invalid feed kind")
	ErrUnavailable = errors.New("feed storage unavailable")
)

// NormalizeKind maps query/request feed kind inputs (including plural aliases
// such as "videos", "moments", "articles", "posts", "illustrations", "photos",
// "questions", "entries", "wiki") to their canonical form.
func NormalizeKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case KindAll:
		return KindAll, true
	case KindVideo, "videos":
		return KindVideo, true
	case KindMoment, "moments":
		return KindMoment, true
	case KindArticle, "articles":
		return KindArticle, true
	case KindPost, "posts", "circle_post":
		return KindPost, true
	case KindRepost, "reposts":
		return KindRepost, true
	case KindLive, "lives":
		return KindLive, true
	case KindAnswer, "answers":
		return KindAnswer, true
	case KindIllustration, "illustrations":
		return KindIllustration, true
	case KindManga:
		return KindManga, true
	case KindPhoto, "photos":
		return KindPhoto, true
	case KindQuestion, "questions":
		return KindQuestion, true
	case KindEntry, "entries", "wiki":
		return KindEntry, true
	default:
		return "", false
	}
}

// MergePrefix returns the deterministic cursor tie-break prefix for a canonical feed kind.
// Videos keep "v:" and moments keep "m:" for 100% compatibility with existing compound cursors.
func MergePrefix(kind string) string {
	switch kind {
	case KindVideo:
		return "v:"
	case KindMoment:
		return "m:"
	default:
		return kind + ":"
	}
}

// VideoMergeID formats a numeric videoId into the fixed-width lexicographical merge key.
func VideoMergeID(videoID int64) string {
	if videoID < 0 {
		videoID = 0
	}
	return fmt.Sprintf("v:%020d", videoID)
}

// MergeID computes the deterministic compound cursor ID for a polymorphic FeedItem.
func MergeID(item content.FeedItem) string {
	kind, ok := NormalizeKind(item.Kind)
	if !ok || kind == KindAll {
		kind = strings.ToLower(strings.TrimSpace(item.Kind))
	}
	if kind == KindVideo {
		if vid := ExtractInt64(item.Extra, "videoId"); vid > 0 {
			return VideoMergeID(vid)
		}
		if vid, err := strconv.ParseInt(strings.TrimSpace(item.ID), 10, 64); err == nil && vid > 0 {
			return VideoMergeID(vid)
		}
		return "v:" + strings.TrimSpace(item.ID)
	}
	if kind == KindMoment {
		return "m:" + strings.TrimSpace(item.ID)
	}
	return kind + ":" + strings.TrimSpace(item.ID)
}

// ExtractInt64 reads an integer value stored inside a generic Extra map across numeric representations.
func ExtractInt64(extra map[string]any, key string) int64 {
	if extra == nil {
		return 0
	}
	v, ok := extra[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case int32:
		return int64(n)
	case uint64:
		return int64(n)
	case uint32:
		return int64(n)
	case float64:
		return int64(n)
	case float32:
		return int64(n)
	case string:
		if parsed, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64); err == nil {
			return parsed
		}
	}
	return 0
}

// InboxEntry is a denormalized write-fanout pointer stored in the private feed-inbox collection.
type InboxEntry struct {
	RecipientAccountID string
	Item               content.FeedItem
	MergeID            string
	ExpiresAt          int64
}

// InboxQuery queries write-fanout inbox entries for one recipient account.
type InboxQuery struct {
	RecipientAccountID string
	AuthorAccountIDs   []string
	Kind               string // "" or "all" matches every kind
	BeforeCreatedAt    int64
	BeforeMergeID      string
	HasCursor          bool
	AfterCreatedAt     int64 // when > 0, returns strictly createdAt > AfterCreatedAt
	Limit              int
	Now                int64
}

// Watermark tracks the viewer's last read position for a canonical feed kind.
type Watermark struct {
	AccountID  string
	Kind       string
	LastReadAt int64
	LastItemID string
	UpdatedAt  int64
}

// PublishOutcome reports whether PublishToFollowers fanned out via async job, direct write,
// or skipped write-fanout because the author crossed the celebrity pull-mode threshold.
type PublishOutcome struct {
	Mode            string
	EnqueuedBatches int
	InsertedCount   int
}

// Fanout is the narrow write-fanout port (feed.fanout@1) implementing hybrid push/pull fanout.
type Fanout interface {
	PublishToFollowers(ctx context.Context, item content.FeedItem, followerAccountIDs []string, totalFollowers int64) (PublishOutcome, error)
}

// Store is the persistence contract (feed.store@1) for private feed-inbox and feed-watermarks collections.
type Store interface {
	BatchInsertInbox(ctx context.Context, item content.FeedItem, recipientAccountIDs []string, expiresAt int64) (int, error)
	ListInbox(ctx context.Context, q InboxQuery) ([]content.FeedItem, bool, error)
	CountInboxUnread(ctx context.Context, recipientAccountID string, authorAccountIDs []string, kind string, afterCreatedAt int64, capLimit int, now int64) (int, bool, error)
	UpsertWatermark(ctx context.Context, accountID, kind string, lastReadAt int64, lastItemID string, now int64) (Watermark, error)
	GetWatermark(ctx context.Context, accountID, kind string) (Watermark, bool, error)
}

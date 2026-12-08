package api

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

var (
	ErrNotFound             = errors.New("tag not found")
	ErrDuplicate            = errors.New("tag name already exists")
	ErrLocked               = errors.New("tag is locked")
	ErrMerged               = errors.New("tag is merged into another tag")
	ErrCycle                = errors.New("tag hierarchy or merge cycle detected")
	ErrDepthExceeded        = errors.New("tag parent depth limit exceeded")
	ErrParentLimitReached   = errors.New("tag parent limit reached")
	ErrSubscriptionLimit    = errors.New("tag subscription limit reached")
	ErrFeaturedLimit        = errors.New("tag featured works limit reached")
	ErrInvalidTarget        = errors.New("invalid target tag")
	ErrUserCreationDisabled = errors.New("user tag creation disabled")
)

type LocalizedName struct {
	Locale      string
	PrimaryName string
	Aliases     []string
}

type TagFeaturedWork struct {
	Kind    string
	ID      string
	Order   int
	AddedBy string
	AddedAt int64
}

type Tag struct {
	TagID           int64
	DefaultLocale   string
	Names           []LocalizedName
	DisplayName     string
	DisplayLocale   string
	WikiDescription map[string]string
	WikiSummary     map[string]string
	CoverKey        string
	ParentTagIDs    []int64
	MergedIntoTagID int64
	Locked          bool
	AutoLockExempt  bool
	LockReason      string
	LockedByAccount string
	LockedAt        int64
	UsageCount      int64
	SubscriberCount int64
	FeaturedWorks   []TagFeaturedWork
	CreatedAt       int64
	UpdatedAt       int64
}

// TagCard is the unnamed struct alias exposed via tags.cards@1 so sibling
// domains (blocking, videos, profiles) hydrate tags without cross-domain Go imports.
type TagCard = struct {
	TagID         int64
	DefaultLocale string
	DisplayName   string
}

type Cards interface {
	BatchByIDs(ctx context.Context, tagIDs []int64) (map[int64]TagCard, error)
	BatchTermsByIDs(ctx context.Context, tagIDs []int64) (map[int64][]string, error)
}

// ResolvedTagCard is the unnamed struct alias exposed via tags.resolve@1.0.0 so
// sibling leaves resolve canonical merges, localized names, and lock state
// without importing video/tags/api.
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// TagResolver is provided by domains.tags.repository as capability tags.resolve@1.0.0.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// ContentRegistry exposes read-only access to passive tags.content-sources@1 contributors.
type ContentRegistry interface {
	ListSources() []content.TagContentSource
	Lookup(kind string) (content.TagContentSource, bool)
}

type CreateInput struct {
	DefaultLocale string
	Names         []LocalizedName
	Now           int64
}

type UpdateInput struct {
	TagID         int64
	DefaultLocale *string
	Names         []LocalizedName
	Now           int64
}

type SearchQuery struct {
	Query           string
	IDs             []int64
	AcceptedLocales []string
	Page            int
	PageSize        int
}

type WikiRevision struct {
	TagID           int64
	RevisionNumber  int64
	EditorAccountID string
	WikiSummary     map[string]string
	WikiDescription map[string]string
	CoverKey        string
	EditComment     string
	CreatedAt       int64
}

type UpdateWikiInput struct {
	TagID              int64
	WikiSummary        map[string]string
	WikiSummarySet     bool
	WikiDescription    map[string]string
	WikiDescriptionSet bool
	CoverKey           *string
	EditComment        string
	EditorAccountID    string
	Now                int64
}

type LockInput struct {
	TagID          int64
	Reason         string
	ActorAccountID string
	Now            int64
}

type MergeResult struct {
	SourceTagID         int64
	CanonicalTagID      int64
	RepointedAliasCount int64
	MovedSubscribers    int64
}

type SubscribedTag struct {
	Tag          Tag
	SubscribedAt int64
}

type Repository interface {
	TagResolver

	Create(ctx context.Context, in CreateInput) (Tag, error)
	Update(ctx context.Context, in UpdateInput) (Tag, error)
	Delete(ctx context.Context, tagID int64) error
	Search(ctx context.Context, q SearchQuery) ([]Tag, int64, error)
	GetByID(ctx context.Context, tagID int64, acceptedLocales []string) (Tag, error)

	UpdateWiki(ctx context.Context, in UpdateWikiInput) (Tag, WikiRevision, error)
	ListWikiRevisions(ctx context.Context, tagID int64, page, pageSize int) ([]WikiRevision, int64, error)
	GetHierarchyAndSynonyms(ctx context.Context, tagID int64, acceptedLocales []string) (parents []Tag, children []Tag, synonyms []Tag, err error)

	AddParent(ctx context.Context, tagID, parentTagID int64, maxDepth, maxParents int, now int64) (Tag, error)
	RemoveParent(ctx context.Context, tagID, parentTagID int64, now int64) (Tag, error)

	MergeTag(ctx context.Context, sourceTagID, targetTagID int64, now int64) (MergeResult, error)
	UnmergeTag(ctx context.Context, tagID int64, now int64) (Tag, error)

	LockTag(ctx context.Context, in LockInput) (Tag, error)
	UnlockTag(ctx context.Context, tagID int64, now int64) (Tag, error)

	Subscribe(ctx context.Context, accountID string, tagID int64, maxSubscriptions int, now int64) (canonicalTagID int64, created bool, subscriberCount int64, err error)
	Unsubscribe(ctx context.Context, accountID string, tagID int64, now int64) (canonicalTagID int64, removed bool, subscriberCount int64, err error)
	IsSubscribed(ctx context.Context, accountID string, tagID int64) (bool, error)
	ListSubscribedTags(ctx context.Context, accountID string, acceptedLocales []string, page, pageSize int) ([]SubscribedTag, int64, error)
	ExportSubscribedTags(ctx context.Context, accountID string) ([]SubscribedTag, error)
	CleanupAccountSubscriptions(ctx context.Context, accountID string) error

	SetFeaturedWorks(ctx context.Context, tagID int64, works []TagFeaturedWork, maxFeatured int, now int64) (Tag, error)
	RemoveFeaturedWork(ctx context.Context, tagID int64, kind, workID string, now int64) (Tag, error)

	SearchLocalTags(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error)
}

// ProjectLocalizedText picks the best localized text entry from a locale->text map
// following the BCP-47 fallback chain (exact -> base -> defaultLocale -> en -> first).
func ProjectLocalizedText(entries map[string]string, defaultLocale string, accepted []string) (text, locale string) {
	if len(entries) == 0 {
		return "", ""
	}
	type pair struct {
		locale string
		text   string
	}
	byLocale := make(map[string]pair, len(entries))
	keys := slices.Sorted(maps.Keys(entries))
	for _, k := range keys {
		val := strings.TrimSpace(entries[k])
		if val == "" {
			continue
		}
		byLocale[strings.ToLower(expression.NormalizeLocale(k))] = pair{locale: k, text: val}
	}
	if len(byLocale) == 0 {
		return "", ""
	}
	for _, cand := range accepted {
		norm := strings.ToLower(expression.NormalizeLocale(cand))
		if p, ok := byLocale[norm]; ok {
			return p.text, p.locale
		}
		if base, _, cut := strings.Cut(norm, "-"); cut {
			if p, ok := byLocale[base]; ok {
				return p.text, p.locale
			}
		}
	}
	defNorm := strings.ToLower(expression.NormalizeLocale(defaultLocale))
	if p, ok := byLocale[defNorm]; ok {
		return p.text, p.locale
	}
	if base, _, cut := strings.Cut(defNorm, "-"); cut {
		if p, ok := byLocale[base]; ok {
			return p.text, p.locale
		}
	}
	if p, ok := byLocale["en"]; ok {
		return p.text, p.locale
	}
	for _, k := range keys {
		if val := strings.TrimSpace(entries[k]); val != "" {
			return val, k
		}
	}
	return "", ""
}

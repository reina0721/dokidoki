// Package api defines domain models, sentinel errors, and storage ports for long-form articles,
// anthologies, revision snapshots, and reader errata.
package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	FormatMarkdown = "markdown"
	FormatAST      = "ast"

	VisibilityPublic        = "public"
	VisibilityFollowersOnly = "followers_only"
	VisibilityUnlisted      = "unlisted"
	VisibilityPrivate       = "private"
	VisibilitySponsorsOnly  = "sponsors_only"
	VisibilityVIPOnly       = "vip_only"
	VisibilityPaid          = "paid"

	StatusDraft     = "draft"
	StatusPending   = "pending"
	StatusPublished = "published"
	StatusRejected  = "rejected"
	StatusArchived  = "archived"

	ErrataStatusPending  = "pending"
	ErrataStatusAccepted = "accepted"
	ErrataStatusRejected = "rejected"

	CommentPolicyOpen             = "open"
	CommentPolicyFollowersOnly    = "followers_only"
	CommentPolicyFollowersMinDays = "followers_min_days"
	CommentPolicyPreModeration    = "pre_moderation"
	CommentPolicyClosed           = "closed"

	PurposeArticleCover = "article-cover"
	PurposeArticleImage = "article-image"
)

var (
	ErrNotFound               = errors.New("article not found")
	ErrForbidden              = errors.New("article access forbidden")
	ErrConflict               = errors.New("article conflict")
	ErrAlreadyPublished       = errors.New("article already published")
	ErrRevisionNotFound       = errors.New("article revision not found")
	ErrAnthologyNotFound      = errors.New("anthology not found")
	ErrAnthologyArticleAccess = errors.New("anthology article not owned by author")
	ErrErrataNotFound         = errors.New("article errata not found")
	ErrErrataAlreadyReviewed  = errors.New("article errata already reviewed")
	ErrErrataExcerptNotFound  = errors.New("errata excerpt not found in current revision")
	ErrAssetOwnershipMismatch = errors.New("asset ownership mismatch")
)

// ASTBlock is one validated structured rich-text block stored on format="ast" articles.
type ASTBlock struct {
	ID        string
	Type      string
	Level     int
	Text      string
	Language  string
	Items     []string
	ImageKey  string
	EmbedKind string
	EmbedID   string
}

// TOCEntry represents one heading entry extracted for the table of contents.
type TOCEntry struct {
	ID    string
	Level int
	Text  string
}

// ParagraphAnchor maps a normalized content block to a deterministic SHA-256[:16] anchor hash.
type ParagraphAnchor struct {
	Index   int
	Hash    string
	Preview string
}

// EmbedRef references an internal platform entity embedded within an article.
type EmbedRef struct {
	Kind string
	ID   string
}

// CommentPolicy controls who can comment on an article.
type CommentPolicy struct {
	Mode          string
	MinFollowDays int
}

// IPRegion stores the coarse province/country region captured at publish time.
type IPRegion struct {
	CountryCode string
	RegionName  string
}

// Article is the canonical persisted representation of a long-form article.
type Article struct {
	ArticleID                   string
	AuthorAccountID             string
	AuthorUID                   int64
	Title                       string
	Summary                     string
	Cover                       string
	Format                      string
	Markdown                    string
	ASTBlocks                   []ASTBlock
	SanitizedHTML               string
	WordCount                   int
	ReadingTimeSeconds          int
	TOC                         []TOCEntry
	Paragraphs                  []ParagraphAnchor
	EmbeddedRefs                []EmbedRef
	ImageKeys                   []string
	Tags                        []string
	TagIDs                      []int64
	Visibility                  string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	Status                      string
	RejectReason                string
	AgeRating                   string
	YouthPoolApproved           bool
	CommentPolicy               CommentPolicy
	IPRegion                    *IPRegion
	CurrentRevision             int
	ViewCount                   int64
	CreatedAt                   int64
	UpdatedAt                   int64
}

// Revision is an immutable content snapshot stored in article-revisions.
type Revision struct {
	ArticleID       string
	RevisionNumber  int
	Title           string
	Summary         string
	Format          string
	Markdown        string
	ASTBlocks       []ASTBlock
	ChangeSummary   string
	EditorAccountID string
	ErrataID        string
	CreatedAt       int64
}

// Errata is a reader-proposed correction targeting an article revision or paragraph.
type Errata struct {
	ErrataID          string
	ArticleID         string
	RevisionNumber    int
	ProposerAccountID string
	ProposerUID       int64
	ParagraphHash     string
	OriginalExcerpt   string
	SuggestedExcerpt  string
	Reason            string
	Status            string
	ReviewNote        string
	ReviewedBy        string
	CreatedAt         int64
	ReviewedAt        int64
}

// AnthologyItem binds an owned article to an ordered chapter slot within an anthology.
type AnthologyItem struct {
	ArticleID    string
	Order        int
	ChapterTitle string
}

// Anthology represents a creator's serialized column or anthology collection.
type Anthology struct {
	AnthologyID     string
	OwnerAccountID  string
	OwnerUID        int64
	Title           string
	Description     string
	Cover           string
	Completed       bool
	Items           []AnthologyItem
	SubscriberCount int64
	CreatedAt       int64
	UpdatedAt       int64
}

// AnthologySubscription records one user's subscription to an anthology.
type AnthologySubscription struct {
	AnthologyID  string
	AccountID    string
	SubscribedAt int64
}

type CreateArticleInput struct {
	AuthorAccountID             string
	AuthorUID                   int64
	Title                       string
	Summary                     string
	Cover                       string
	Format                      string
	Markdown                    string
	ASTBlocks                   []ASTBlock
	SanitizedHTML               string
	WordCount                   int
	ReadingTimeSeconds          int
	TOC                         []TOCEntry
	Paragraphs                  []ParagraphAnchor
	EmbeddedRefs                []EmbedRef
	ImageKeys                   []string
	Tags                        []string
	TagIDs                      []int64
	Visibility                  string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	Status                      string
	AgeRating                   string
	CommentPolicy               CommentPolicy
	IPRegion                    *IPRegion
	ChangeSummary               string
	Now                         int64
}

type UpdateArticleInput struct {
	ArticleID                   string
	ActorAccountID              string
	Title                       *string
	Summary                     *string
	Cover                       *string
	Format                      *string
	Markdown                    *string
	ASTBlocks                   []ASTBlock
	ASTBlocksSet                bool
	SanitizedHTML               *string
	WordCount                   *int
	ReadingTimeSeconds          *int
	TOC                         []TOCEntry
	Paragraphs                  []ParagraphAnchor
	EmbeddedRefs                []EmbedRef
	ImageKeys                   []string
	ContentUpdated              bool
	Tags                        []string
	TagsSet                     bool
	TagIDs                      []int64
	TagIDsSet                   bool
	Visibility                  *string
	RequiredTierID              *string
	IsTrialPreview              *bool
	ContainsCommercialPromotion *bool
	DisclosureLabel             *string
	Status                      *string
	AgeRating                   *string
	CommentPolicy               *CommentPolicy
	IPRegion                    *IPRegion
	ChangeSummary               string
	Now                         int64
}

type ListArticlesQuery struct {
	AuthorAccountID string
	AuthorUID       int64
	Tag             string
	Query           string
	Status          string
	Visibility      string
	YouthOnly       bool
	ExcludedAuthors []string
	ExcludedTagIDs  []int64
	Page            int
	PageSize        int
	SortBy          string
	SortOrder       string
}

type SpaceListQuery struct {
	AuthorAccountID     string
	IncludeFollowers    bool
	IncludeAllVisibles  bool
	Query               string
	Sort                string
	MinCreatedAt        int64
	YouthOnly           bool
	Limit               int
	CursorTime          int64
	CursorID            string
}

type FeedListQuery struct {
	AuthorAccountIDs []string
	BeforeCreatedAt  int64
	BeforeID         string
	HasCursor        bool
	Limit            int
}

type CreateAnthologyInput struct {
	OwnerAccountID string
	OwnerUID       int64
	Title          string
	Description    string
	Cover          string
	Completed      bool
	Now            int64
}

type UpdateAnthologyInput struct {
	AnthologyID    string
	ActorAccountID string
	Title          *string
	Description    *string
	Cover          *string
	Completed      *bool
	Now            int64
}

type ListAnthologiesQuery struct {
	OwnerAccountID string
	OwnerUID       int64
	Query          string
	Completed      *bool
	Page           int
	PageSize       int
}

type CreateErrataInput struct {
	ArticleID         string
	RevisionNumber    int
	ProposerAccountID string
	ProposerUID       int64
	ParagraphHash     string
	OriginalExcerpt   string
	SuggestedExcerpt  string
	Reason            string
	Now               int64
}

type AcceptErrataInput struct {
	ArticleID        string
	ErrataID         string
	ActorAccountID   string
	ReviewNote       string
	ChangeSummary    string
	ApplyReplacement bool
	NewFormat        string
	NewMarkdown      string
	NewASTBlocks     []ASTBlock
	NewSanitizedHTML string
	NewWordCount     int
	NewReadingTime   int
	NewTOC           []TOCEntry
	NewParagraphs    []ParagraphAnchor
	NewEmbeddedRefs  []EmbedRef
	NewImageKeys     []string
	Now              int64
}

type RejectErrataInput struct {
	ArticleID      string
	ErrataID       string
	ActorAccountID string
	ReviewNote     string
	Now            int64
}

type ExportBundle struct {
	Articles               []Article
	Anthologies            []Anthology
	AnthologySubscriptions []AnthologySubscription
	Errata                 []Errata
}

// Store is the persistence contract owned by domains.articles.
type Store interface {
	CreateArticle(ctx context.Context, in CreateArticleInput) (Article, error)
	GetArticle(ctx context.Context, articleID string) (Article, error)
	BatchGetArticles(ctx context.Context, articleIDs []string) (map[string]Article, error)
	ListPublicArticles(ctx context.Context, q ListArticlesQuery) ([]Article, int64, error)
	ListAuthorArticles(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]Article, int64, error)
	UpdateArticle(ctx context.Context, in UpdateArticleInput) (Article, error)
	DeleteArticle(ctx context.Context, articleID, actorAccountID string, isAdmin bool, now int64) error

	ListSpaceArticles(ctx context.Context, q SpaceListQuery) ([]Article, bool, error)
	CountSpaceArticles(ctx context.Context, q SpaceListQuery) (int64, error)
	ListFeedArticles(ctx context.Context, q FeedListQuery) ([]Article, bool, error)
	ListArticlesByTagIDs(ctx context.Context, q content.TagContentQuery) ([]Article, bool, error)
	CountArticlesByTagIDs(ctx context.Context, tagIDs []int64) (int64, error)

	ListPendingArticles(ctx context.Context, page, pageSize int) ([]Article, int64, error)
	ApproveArticle(ctx context.Context, articleID string, youthPoolApproved *bool, editorID string, now int64) (Article, error)
	RejectArticle(ctx context.Context, articleID, reason, editorID string, now int64) (Article, error)

	ListRevisions(ctx context.Context, articleID string, page, pageSize int) ([]Revision, int64, error)
	GetRevision(ctx context.Context, articleID string, revisionNumber int) (Revision, error)

	CreateErrata(ctx context.Context, in CreateErrataInput) (Errata, error)
	GetErrata(ctx context.Context, articleID, errataID string) (Errata, error)
	ListErrata(ctx context.Context, articleID string, viewerAccountID string, isAuthor bool, status string, page, pageSize int) ([]Errata, int64, error)
	AcceptErrata(ctx context.Context, in AcceptErrataInput) (Errata, Article, *Revision, error)
	RejectErrata(ctx context.Context, in RejectErrataInput) (Errata, error)

	CreateAnthology(ctx context.Context, in CreateAnthologyInput) (Anthology, error)
	GetAnthology(ctx context.Context, anthologyID string) (Anthology, error)
	ListAnthologies(ctx context.Context, q ListAnthologiesQuery) ([]Anthology, int64, error)
	UpdateAnthology(ctx context.Context, in UpdateAnthologyInput) (Anthology, error)
	DeleteAnthology(ctx context.Context, anthologyID, actorAccountID string) error
	SetAnthologyArticles(ctx context.Context, anthologyID, actorAccountID string, items []AnthologyItem, now int64) (Anthology, error)
	SubscribeAnthology(ctx context.Context, anthologyID, accountID string, now int64) (Anthology, bool, error)
	UnsubscribeAnthology(ctx context.Context, anthologyID, accountID string) (Anthology, bool, error)
	IsSubscribedAnthology(ctx context.Context, anthologyID, accountID string) (bool, error)
	ListSubscribedAnthologies(ctx context.Context, accountID string, page, pageSize int) ([]Anthology, int64, error)

	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

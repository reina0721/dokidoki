// Package api defines domain models, sentinel errors, narrow cross-leaf ports,
// and storage contracts for unified community articles, circle discussions,
// isolated working drafts, immutable revision snapshots, reader errata,
// collaborator handshakes, controlled non-image attachments, and anthologies.
package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	FormatMarkdown = "markdown"
	FormatAST      = "ast"

	VisibilityPublic            = "public"
	VisibilityFollowersOnly     = "followers_only"
	VisibilityCircleMembersOnly = "circle_members_only"
	VisibilitySponsorsOnly      = "sponsors_only"
	VisibilityVIPOnly           = "vip_only"
	VisibilityPaid              = "paid"
	VisibilityPassword          = "password"
	VisibilityUnlisted          = "unlisted"
	VisibilityPrivate           = "private"

	StatusDraft     = "draft"
	StatusPending   = "pending"
	StatusPublished = "published"
	StatusRejected  = "rejected"
	StatusArchived  = "archived"

	ErrataStatusPending  = "pending"
	ErrataStatusAccepted = "accepted"
	ErrataStatusRejected = "rejected"

	CollabStatusPending  = "pending"
	CollabStatusAccepted = "accepted"
	CollabStatusDeclined = "declined"
	CollabStatusRevoked  = "revoked"

	CommentPolicyOpen             = "open"
	CommentPolicyFollowersOnly    = "followers_only"
	CommentPolicyFollowersMinDays = "followers_min_days"
	CommentPolicyPreModeration    = "pre_moderation"
	CommentPolicyClosed           = "closed"

	PurposeArticleCover      = "article-cover"
	PurposeArticleImage      = "article-image"
	PurposeArticleAttachment = "article-attachment"

	CircleSortLastReplied = "last_replied"
	CircleSortLatest      = "latest"
	CircleSortHot         = "hot"
)

var (
	ErrNotFound               = errors.New("article not found")
	ErrForbidden              = errors.New("article access forbidden")
	ErrConflict               = errors.New("article conflict")
	ErrDraftVersionConflict   = errors.New("article working draft version conflict")
	ErrDraftNotFound          = errors.New("article working draft not found")
	ErrAlreadyPublished       = errors.New("article already published")
	ErrCircleLocked           = errors.New("circle post is locked")
	ErrCircleNotMounted       = errors.New("article is not mounted to a circle")
	ErrRevisionNotFound       = errors.New("article revision not found")
	ErrAnthologyNotFound      = errors.New("anthology not found")
	ErrAnthologyArticleAccess = errors.New("anthology article not owned by author")
	ErrErrataNotFound         = errors.New("article errata not found")
	ErrErrataAlreadyReviewed  = errors.New("article errata already reviewed")
	ErrErrataExcerptNotFound  = errors.New("errata excerpt not found in current revision")
	ErrCollaboratorNotFound   = errors.New("article collaborator not found")
	ErrCollaboratorConflict   = errors.New("article collaborator state conflict")
	ErrAttachmentNotFound     = errors.New("article attachment not found")
	ErrAttachmentLimitReached = errors.New("article attachment limit reached")
	ErrInvalidAttachmentMagic = errors.New("unsafe or unsupported attachment file header")
	ErrInvalidPassword        = errors.New("invalid article password")
	ErrAssetOwnershipMismatch = errors.New("asset ownership mismatch")
)

// GalleryImage represents one image slot inside an image or 1..12 gallery block.
type GalleryImage struct {
	ImageKey string
	Alt      string
	Caption  string
	Width    int
	Height   int
	BlurHash string
}

// ASTBlock is one validated structured rich-document block with a persistent BlockID.
type ASTBlock struct {
	ID             string
	Type           string
	Level          int
	Text           string
	Title          string
	Attribution    string
	Language       string
	Filename       string
	HighlightLines string
	ListKind       string
	Items          []string
	Checked        []bool
	CalloutKind    string
	Spoiler        bool
	Headers        []string
	Alignments     []string
	Rows           [][]string
	ImageKey       string
	Caption        string
	Width          int
	Height         int
	BlurHash       string
	Images         []GalleryImage
	EmbedKind      string
	EmbedID        string
	StartSeconds   int
	AttachmentID   string
	FootnoteID     string
	Children       []ASTBlock
}

// TOCEntry represents one heading entry extracted for the table of contents.
type TOCEntry struct {
	ID      string
	BlockID string
	Level   int
	Text    string
}

// ParagraphAnchor maps a normalized content block to both its persistent BlockID
// and deterministic SHA-256[:16] text hash.
type ParagraphAnchor struct {
	Index   int
	BlockID string
	Hash    string
	Preview string
}

// EmbedRef references an internal platform entity embedded within an article.
type EmbedRef struct {
	Kind         string
	ID           string
	StartSeconds int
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

// AccessGate describes non-blocking 200 OK trial-preview truncation state for gated articles.
type AccessGate struct {
	Locked                bool
	GateKind              string
	RequiredTierID        string
	PreviewBlockCount     int
	HiddenBlockCount      int
	HiddenWordCount       int
	HiddenAttachmentCount int
}

// Article is the canonical persisted representation of a unified community article or circle post.
type Article struct {
	ArticleID                   string
	ArticleNo                   int64
	ShortCode                   string
	AuthorAccountID             string
	AuthorUID                   int64
	CollaboratorAccountIDs      []string
	CollaboratorUIDs            []int64
	Title                       string
	Subtitle                    string
	Summary                     string
	Cover                       string
	Format                      string
	Markdown                    string
	ASTBlocks                   []ASTBlock
	SanitizedHTML               string
	TOC                         []TOCEntry
	Paragraphs                  []ParagraphAnchor
	PaywallAfterBlockID         string
	WordCount                   int
	ReadingTimeSeconds          int
	EmbeddedRefs                []EmbedRef
	ImageKeys                   []string
	AttachmentCount             int
	HasMath                     bool
	HasCode                     bool
	Partition                   string
	SubPartition                string
	Tags                        []string
	TagIDs                      []int64
	CircleID                    string
	FlairID                     string
	TemplateValues              map[string]string
	CircleOnly                  bool
	CirclePinned                bool
	CircleEssence               bool
	CircleEssenceCategory       string
	CircleLocked                bool
	Visibility                  string
	PasswordHash                string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	Status                      string
	Flagged                     bool
	RejectReason                string
	AgeRating                   string
	YouthPoolApproved           bool
	CommentPolicy               CommentPolicy
	IPRegion                    *IPRegion
	CurrentRevision             int
	HasUnpublishedDraft         bool
	ViewCount                   int64
	ReplyCount                  int64
	AnnotationCount             int64
	LikeCount                   int64
	CoinCount                   int64
	FavoriteCount               int64
	HotScore                    float64
	LastRepliedAt               int64
	PublishedAt                 int64
	CreatedAt                   int64
	UpdatedAt                   int64
}

// WorkingDraft stores an isolated draft or in-progress unpublished revision of a live article.
type WorkingDraft struct {
	ArticleID                   string
	AuthorAccountID             string
	AuthorUID                   int64
	DraftVersion                int64
	BaseRevision                int
	Title                       string
	Subtitle                    string
	Summary                     string
	Cover                       string
	Format                      string
	Markdown                    string
	ASTBlocks                   []ASTBlock
	EmbeddedRefs                []EmbedRef
	Partition                   string
	SubPartition                string
	Tags                        []string
	TagIDs                      []int64
	CircleID                    string
	FlairID                     string
	TemplateValues              map[string]string
	CircleOnly                  bool
	Visibility                  string
	PasswordHash                string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	AgeRating                   string
	CommentPolicy               CommentPolicy
	ChangeSummary               string
	CreatedAt                   int64
	UpdatedAt                   int64
}

// Revision is an immutable formal release snapshot stored in article-revisions.
type Revision struct {
	ArticleID       string
	RevisionNumber  int
	Title           string
	Subtitle        string
	Summary         string
	Format          string
	Markdown        string
	ASTBlocks       []ASTBlock
	WordCount       int
	ChangeSummary   string
	EditorAccountID string
	ErrataID        string
	CreatedAt       int64
}

// Errata is a reader-proposed correction targeting an article revision, blockId, or paragraphHash.
type Errata struct {
	ErrataID          string
	ArticleID         string
	RevisionNumber    int
	ProposerAccountID string
	ProposerUID       int64
	BlockID           string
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

// Collaborator represents one co-author handshake entry in article-collaborators.
type Collaborator struct {
	ArticleID   string
	AccountID   string
	UID         int64
	RoleLabel   string
	SortOrder   int
	Status      string
	InvitedBy   string
	CreatedAt   int64
	RespondedAt int64
}

// Attachment represents one controlled non-image file bound to an article in article-attachments.
type Attachment struct {
	AttachmentID      string
	ArticleID         string
	UploaderAccountID string
	AssetKey          string
	Filename          string
	MIMEType          string
	SizeBytes         int64
	SHA256            string
	Description       string
	SortOrder         int
	DownloadCount     int64
	CreatedAt         int64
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
	ArticleID                   string
	AuthorAccountID             string
	AuthorUID                   int64
	Title                       string
	Subtitle                    string
	Summary                     string
	Cover                       string
	Format                      string
	Markdown                    string
	ASTBlocks                   []ASTBlock
	SanitizedHTML               string
	TOC                         []TOCEntry
	Paragraphs                  []ParagraphAnchor
	PaywallAfterBlockID         string
	WordCount                   int
	ReadingTimeSeconds          int
	EmbeddedRefs                []EmbedRef
	ImageKeys                   []string
	HasMath                     bool
	HasCode                     bool
	Partition                   string
	SubPartition                string
	Tags                        []string
	TagIDs                      []int64
	CircleID                    string
	FlairID                     string
	TemplateValues              map[string]string
	CircleOnly                  bool
	Visibility                  string
	PasswordHash                string
	RequiredTierID              string
	IsTrialPreview              bool
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	Status                      string
	Flagged                     bool
	AgeRating                   string
	CommentPolicy               CommentPolicy
	IPRegion                    *IPRegion
	HotScore                    float64
	ChangeSummary               string
	Now                         int64
}

type UpdateArticleInput struct {
	ArticleID                   string
	ActorAccountID              string
	Title                       *string
	Subtitle                    *string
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
	PaywallAfterBlockID         *string
	EmbeddedRefs                []EmbedRef
	ImageKeys                   []string
	HasMath                     *bool
	HasCode                     *bool
	ContentUpdated              bool
	Partition                   *string
	SubPartition                *string
	Tags                        []string
	TagsSet                     bool
	TagIDs                      []int64
	TagIDsSet                   bool
	CircleID                    *string
	FlairID                     *string
	TemplateValues              map[string]string
	TemplateValuesSet           bool
	CircleOnly                  *bool
	Visibility                  *string
	PasswordHash                *string
	RequiredTierID              *string
	IsTrialPreview              *bool
	ContainsCommercialPromotion *bool
	DisclosureLabel             *string
	Status                      *string
	Flagged                     *bool
	AgeRating                   *string
	CommentPolicy               *CommentPolicy
	IPRegion                    *IPRegion
	ChangeSummary               string
	ClearWorkingDraft           bool
	Now                         int64
}

type CreateWorkingDraftInput struct {
	AuthorAccountID string
	AuthorUID       int64
	Title           string
	Subtitle        string
	Summary         string
	Cover           string
	Format          string
	Markdown        string
	ASTBlocks       []ASTBlock
	EmbeddedRefs    []EmbedRef
	Partition       string
	SubPartition    string
	Tags            []string
	TagIDs          []int64
	CircleID        string
	FlairID         string
	TemplateValues  map[string]string
	CircleOnly      bool
	Visibility      string
	PasswordHash    string
	RequiredTierID  string
	IsTrialPreview  bool
	AgeRating       string
	CommentPolicy   CommentPolicy
	Now             int64
}

type SaveWorkingDraftInput struct {
	ArticleID                   string
	ActorAccountID              string
	ExpectedDraftVersion        int64
	Title                       *string
	Subtitle                    *string
	Summary                     *string
	Cover                       *string
	Format                      *string
	Markdown                    *string
	ASTBlocks                   []ASTBlock
	ASTBlocksSet                bool
	EmbeddedRefs                []EmbedRef
	EmbeddedRefsSet             bool
	Partition                   *string
	SubPartition                *string
	Tags                        []string
	TagsSet                     bool
	TagIDs                      []int64
	TagIDsSet                   bool
	CircleID                    *string
	FlairID                     *string
	TemplateValues              map[string]string
	TemplateValuesSet           bool
	CircleOnly                  *bool
	Visibility                  *string
	PasswordHash                *string
	RequiredTierID              *string
	IsTrialPreview              *bool
	ContainsCommercialPromotion *bool
	DisclosureLabel             *string
	AgeRating                   *string
	CommentPolicy               *CommentPolicy
	ChangeSummary               *string
	Now                         int64
}

type BindAttachmentInput struct {
	ArticleID         string
	UploaderAccountID string
	AssetKey          string
	Filename          string
	MIMEType          string
	SizeBytes         int64
	SHA256            string
	Description       string
	SortOrder         int
	MaxPerArticle     int
	Now               int64
}

type InviteCollaboratorInput struct {
	ArticleID      string
	ActorAccountID string
	TargetAccount  string
	TargetUID      int64
	RoleLabel      string
	SortOrder      int
	Now            int64
}

type CircleMountInput struct {
	ArticleID      string
	ActorAccountID string
	CircleID       string
	PrivateCircle  bool
	FlairID        string
	TemplateValues map[string]string
	CircleOnly     bool
	Now            int64
}

type CircleUnmountInput struct {
	ArticleID       string
	ActorAccountID  string
	ActorUID        int64
	IsModerator     bool
	WasPrivateVenue bool
	Reason          string
	Now             int64
}

type ListArticlesQuery struct {
	AuthorAccountID string
	AuthorUID       int64
	Partition       string
	SubPartition    string
	CircleID        string
	FlairID         string
	VenueFilter     string // "" | "all" | "circle" | "standalone"
	FlaggedOnly     bool
	HasMath         bool
	HasCode         bool
	HasAttachments  bool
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
	AuthorAccountID    string
	IncludeFollowers   bool
	IncludeAllVisibles bool
	Query              string
	Sort               string
	MinCreatedAt       int64
	YouthOnly          bool
	Limit              int
	CursorTime         int64
	CursorID           string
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
	BlockID           string
	ParagraphHash     string
	OriginalExcerpt   string
	SuggestedExcerpt  string
	Reason            string
	Now               int64
}

type AcceptErrataInput struct {
	ArticleID           string
	ErrataID            string
	ActorAccountID      string
	ReviewNote          string
	ChangeSummary       string
	ApplyReplacement    bool
	NewFormat           string
	NewMarkdown         string
	NewASTBlocks        []ASTBlock
	NewSanitizedHTML    string
	NewWordCount        int
	NewReadingTime      int
	NewTOC              []TOCEntry
	NewParagraphs       []ParagraphAnchor
	NewPaywallBlockID   string
	NewEmbeddedRefs     []EmbedRef
	NewImageKeys        []string
	NewHasMath          bool
	NewHasCode          bool
	Now                 int64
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
	WorkingDrafts          []WorkingDraft
	Collaborations         []Collaborator
	Attachments            []Attachment
	Anthologies            []Anthology
	AnthologySubscriptions []AnthologySubscription
	Errata                 []Errata
}

// Resolver exposes fast article reference resolution for articles.resolver@1.
type Resolver interface {
	Resolve(ctx context.Context, ref string) (domain.ResolvedArticle, bool, error)
}

// CircleBoard exposes unified circle post persistence for articles.circle-board@1.
type CircleBoard interface {
	CreateCirclePost(ctx context.Context, in domain.CircleBoardCreateInput) (domain.CircleBoardPost, error)
	GetCirclePost(ctx context.Context, postID string) (domain.CircleBoardPost, bool, error)
	ListCirclePosts(ctx context.Context, q domain.CircleBoardListQuery) ([]domain.CircleBoardPost, int64, error)
	ListCircleEssence(ctx context.Context, q domain.CircleBoardListQuery) (domain.CircleBoardEssenceResult, error)
	UpdateCirclePost(ctx context.Context, in domain.CircleBoardUpdateInput) (domain.CircleBoardPost, bool, error)
	DeleteCirclePostByAuthor(ctx context.Context, postID, actorAccountID string, now int64) (bool, error)
	BumpCirclePost(ctx context.Context, postID string, replyDelta, repliedAt int64, hotGravity float64) (domain.CircleBoardPost, bool, error)
	SetCirclePostPinned(ctx context.Context, postID string, pinned bool, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error)
	SetCirclePostEssence(ctx context.Context, postID string, essence bool, category, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error)
	SetCirclePostLocked(ctx context.Context, postID string, locked bool, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error)
	EjectCirclePostByModerator(ctx context.Context, postID, actorAccountID string, actorUID int64, reason string, now int64) (bool, error)
	ResolveCommentTarget(ctx context.Context, postRef, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error)
}

// ViewCounter records deduplicated article views asynchronously.
type ViewCounter interface {
	Record(articleID, viewerKey string) bool
}

// Store is the persistence contract owned by domains.articles.
type Store interface {
	CreateArticle(ctx context.Context, in CreateArticleInput) (Article, error)
	GetArticle(ctx context.Context, articleRef string) (Article, error)
	BatchGetArticles(ctx context.Context, articleIDs []string) (map[string]Article, error)
	ListPublicArticles(ctx context.Context, q ListArticlesQuery) ([]Article, int64, error)
	ListAuthorArticles(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]Article, int64, error)
	UpdateArticle(ctx context.Context, in UpdateArticleInput) (Article, error)
	DeleteArticle(ctx context.Context, articleRef, actorAccountID string, isAdmin bool, now int64) error

	// Isolated working drafts & CAS auto-save
	CreateWorkingDraft(ctx context.Context, in CreateWorkingDraftInput) (Article, WorkingDraft, error)
	GetWorkingDraft(ctx context.Context, articleRef, actorAccountID string) (Article, WorkingDraft, error)
	SaveWorkingDraft(ctx context.Context, in SaveWorkingDraftInput) (WorkingDraft, WorkingDraft, error)
	DiscardWorkingDraft(ctx context.Context, articleRef, actorAccountID string, now int64) (Article, error)

	// Controlled non-image attachments
	BindAttachment(ctx context.Context, in BindAttachmentInput) (Attachment, error)
	ListAttachments(ctx context.Context, articleID string) ([]Attachment, error)
	GetAttachment(ctx context.Context, articleID, attachmentID string) (Attachment, error)
	DeleteAttachment(ctx context.Context, articleID, attachmentID, actorAccountID string, now int64) error
	IncrementAttachmentDownload(ctx context.Context, articleID, attachmentID string) (Attachment, error)

	// Multi-author collaborator handshake
	ListCollaborators(ctx context.Context, articleID string, includePending bool) ([]Collaborator, error)
	InviteCollaborator(ctx context.Context, in InviteCollaboratorInput) (Collaborator, error)
	RemoveCollaborator(ctx context.Context, articleID, actorAccountID string, targetUID int64, now int64) error
	ListMyCollaborations(ctx context.Context, accountID, status string, page, pageSize int) ([]Collaborator, int64, error)
	RespondCollaboration(ctx context.Context, articleID, accountID string, accept bool, now int64) (Collaborator, Article, error)

	// Circle mounting & non-destructive moderator ejection
	MountToCircle(ctx context.Context, in CircleMountInput) (Article, error)
	UnmountFromCircle(ctx context.Context, in CircleUnmountInput) (Article, string, error)

	// Comment commit hooks, view deltas & anti-fraud counter rollback
	ApplyCommentCommit(ctx context.Context, ev content.CommentCommitEvent, hotGravity float64) error
	FlushViewDeltas(ctx context.Context, deltas map[string]int64) error
	RollbackViews(ctx context.Context, articleRef string, delta int64) error

	// Cross-leaf queries & moderation
	ListSpaceArticles(ctx context.Context, q SpaceListQuery) ([]Article, bool, error)
	CountSpaceArticles(ctx context.Context, q SpaceListQuery) (int64, error)
	ListFeedArticles(ctx context.Context, q FeedListQuery) ([]Article, bool, error)
	ListArticlesByTagIDs(ctx context.Context, q content.TagContentQuery) ([]Article, bool, error)
	CountArticlesByTagIDs(ctx context.Context, tagIDs []int64) (int64, error)
	SearchLocalArticles(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error)
	ModerationSnapshot(ctx context.Context, articleRef string) (content.ModerationSnapshot, bool, error)
	ModerationRemove(ctx context.Context, articleRef, moderatorID, reason string) error
	ModerationRestore(ctx context.Context, articleRef, moderatorID, reason string) error
	ListAnthologySubscriberIDs(ctx context.Context, articleID string) ([]string, error)
	FetchSyndication(ctx context.Context, scope, ref string, limit int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error)

	ListAdminArticles(ctx context.Context, q ListArticlesQuery) ([]Article, int64, error)
	GetAdminArticle(ctx context.Context, articleRef string) (Article, error)
	ListPendingArticles(ctx context.Context, page, pageSize int) ([]Article, int64, error)
	ApproveArticle(ctx context.Context, articleRef string, youthPoolApproved *bool, editorID string, now int64) (Article, error)
	RejectArticle(ctx context.Context, articleRef, reason, editorID string, now int64) (Article, error)

	ListRevisions(ctx context.Context, articleID string, page, pageSize int) ([]Revision, int64, error)
	GetRevision(ctx context.Context, articleID string, revisionNumber int) (Revision, error)

	CreateErrata(ctx context.Context, in CreateErrataInput) (Errata, error)
	GetErrata(ctx context.Context, articleID, errataID string) (Errata, error)
	ListErrata(ctx context.Context, articleID string, viewerAccountID string, isAuthor bool, status string, page, pageSize int) ([]Errata, int64, error)
	AcceptErrata(ctx context.Context, in AcceptErrataInput) (Errata, Article, *Revision, error)
	RejectErrata(ctx context.Context, in RejectErrataInput) (Errata, error)

	CreateAnthology(ctx context.Context, in CreateAnthologyInput) (Anthology, error)
	GetAnthology(ctx context.Context, anthologyID string) (Anthology, error)
	 BatchGetAnthologies(ctx context.Context, anthologyIDs []string) (map[string]Anthology, error)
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

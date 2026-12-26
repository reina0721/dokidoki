package httpapi

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/diff"
)

type GalleryImageDTO struct {
	ImageKey string `json:"imageKey"`
	Alt      string `json:"alt,omitempty"`
	Caption  string `json:"caption,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	BlurHash string `json:"blurHash,omitempty"`
}

type ASTBlockDTO struct {
	ID             string            `json:"id"`
	Type           string            `json:"type"`
	Level          int               `json:"level,omitempty"`
	Text           string            `json:"text,omitempty"`
	Title          string            `json:"title,omitempty"`
	Attribution    string            `json:"attribution,omitempty"`
	Language       string            `json:"language,omitempty"`
	Filename       string            `json:"filename,omitempty"`
	HighlightLines string            `json:"highlightLines,omitempty"`
	ListKind       string            `json:"listKind,omitempty"`
	Items          []string          `json:"items,omitempty"`
	Checked        []bool            `json:"checked,omitempty"`
	CalloutKind    string            `json:"calloutKind,omitempty"`
	Spoiler        bool              `json:"spoiler,omitempty"`
	Headers        []string          `json:"headers,omitempty"`
	Alignments     []string          `json:"alignments,omitempty"`
	Rows           [][]string        `json:"rows,omitempty"`
	ImageKey       string            `json:"imageKey,omitempty"`
	Caption        string            `json:"caption,omitempty"`
	Width          int               `json:"width,omitempty"`
	Height         int               `json:"height,omitempty"`
	BlurHash       string            `json:"blurHash,omitempty"`
	Images         []GalleryImageDTO `json:"images,omitempty"`
	EmbedKind      string            `json:"embedKind,omitempty"`
	EmbedID        string            `json:"embedId,omitempty"`
	StartSeconds   int               `json:"startSeconds,omitempty"`
	AttachmentID   string            `json:"attachmentId,omitempty"`
	FootnoteID     string            `json:"footnoteId,omitempty"`
	Children       []ASTBlockDTO     `json:"children,omitempty"`
}

type TOCEntryDTO struct {
	ID      string `json:"id"`
	BlockID string `json:"blockId,omitempty"`
	Level   int    `json:"level"`
	Text    string `json:"text"`
}

type ParagraphAnchorDTO struct {
	Index   int    `json:"index"`
	BlockID string `json:"blockId,omitempty"`
	Hash    string `json:"hash"`
	Preview string `json:"preview"`
}

type EmbedRefDTO struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	StartSeconds int    `json:"startSeconds,omitempty"`
}

type CommentPolicyDTO struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays,omitempty"`
}

type IPRegionDTO struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
}

type AccessGateDTO struct {
	Locked                bool   `json:"locked"`
	GateKind              string `json:"gateKind"`
	RequiredTierID        string `json:"requiredTierId,omitempty"`
	PreviewBlockCount     int    `json:"previewBlockCount"`
	HiddenBlockCount      int    `json:"hiddenBlockCount"`
	HiddenWordCount       int    `json:"hiddenWordCount"`
	HiddenAttachmentCount int    `json:"hiddenAttachmentCount"`
}

type CircleBadgeDTO struct {
	CircleID   string `json:"circleId"`
	Slug       string `json:"slug,omitempty"`
	Name       string `json:"name,omitempty"`
	Icon       string `json:"icon,omitempty"`
	JoinMode   string `json:"joinMode,omitempty"`
	FlairID    string `json:"flairId,omitempty"`
	FlairName  string `json:"flairName,omitempty"`
	FlairColor string `json:"flairColor,omitempty"`
}

type CollaboratorDTO struct {
	ArticleID   string         `json:"articleId"`
	UID         int64          `json:"uid"`
	User        *AuthorCardDTO `json:"user,omitempty"`
	RoleLabel   string         `json:"roleLabel"`
	SortOrder   int            `json:"sortOrder"`
	Status      string         `json:"status"`
	CreatedAt   string         `json:"createdAt"`
	RespondedAt string         `json:"respondedAt,omitempty"`
}

type CollaborationInviteItemDTO struct {
	Collaboration CollaboratorDTO    `json:"collaboration"`
	Article       *ArticleSummaryDTO `json:"article,omitempty"`
}

type AttachmentDTO struct {
	AttachmentID  string `json:"attachmentId"`
	ArticleID     string `json:"articleId"`
	AssetKey      string `json:"assetKey"`
	Filename      string `json:"filename"`
	MIMEType      string `json:"mimeType"`
	SizeBytes     int64  `json:"sizeBytes"`
	SHA256        string `json:"sha256"`
	Description   string `json:"description,omitempty"`
	SortOrder     int    `json:"sortOrder"`
	DownloadCount int64  `json:"downloadCount"`
	CreatedAt     string `json:"createdAt"`
}

type AttachmentDownloadGrantDTO struct {
	AttachmentID       string            `json:"attachmentId"`
	DownloadURL        string            `json:"downloadUrl"`
	Method             string            `json:"method"`
	Headers            map[string]string `json:"headers,omitempty"`
	Filename           string            `json:"filename"`
	MIMEType           string            `json:"mimeType"`
	SizeBytes          int64             `json:"sizeBytes"`
	SHA256             string            `json:"sha256"`
	ContentDisposition string            `json:"contentDisposition"`
	ExpiresAt          string            `json:"expiresAt"`
	DownloadCount      int64             `json:"downloadCount"`
}

type AnthologyItemInputDTO struct {
	ArticleID    string `json:"articleId"`
	Order        int    `json:"order"`
	ChapterTitle string `json:"chapterTitle,omitempty"`
}

type DiffSegmentDTO struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

type DiffSummaryDTO struct {
	AddedChars     int `json:"addedChars"`
	RemovedChars   int `json:"removedChars"`
	UnchangedChars int `json:"unchangedChars"`
	AddedLines     int `json:"addedLines"`
	RemovedLines   int `json:"removedLines"`
	ChangeCount    int `json:"changeCount"`
}

type AuthorCardDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type EmbeddedCardDTO struct {
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	CoverURL   string `json:"coverUrl,omitempty"`
	AuthorUID  int64  `json:"authorUid,omitempty"`
	AuthorName string `json:"authorName,omitempty"`
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty"`
}

type CommercialDisclosureDTO struct {
	ContainsCommercialPromotion bool   `json:"containsCommercialPromotion"`
	DisclosureLabel             string `json:"disclosureLabel,omitempty"`
	BrandDealID                 string `json:"brandDealId,omitempty"`
	BrandName                   string `json:"brandName,omitempty"`
	Locked                      bool   `json:"locked"`
}

type ArticleSummaryDTO struct {
	ArticleID                   string                   `json:"articleId"`
	ArticleNo                   int64                    `json:"articleNo,omitempty"`
	ShortCode                   string                   `json:"shortCode,omitempty"`
	AuthorUID                   int64                    `json:"authorUid"`
	Author                      *AuthorCardDTO           `json:"author,omitempty"`
	CollaboratorUIDs            []int64                  `json:"collaboratorUids,omitempty"`
	Title                       string                   `json:"title"`
	Subtitle                    string                   `json:"subtitle,omitempty"`
	Summary                     string                   `json:"summary"`
	Cover                       string                   `json:"cover,omitempty"`
	Format                      string                   `json:"format"`
	WordCount                   int                      `json:"wordCount"`
	ReadingTimeSeconds          int                      `json:"readingTimeSeconds"`
	AttachmentCount             int                      `json:"attachmentCount"`
	HasMath                     bool                     `json:"hasMath"`
	HasCode                     bool                     `json:"hasCode"`
	HasPassword                 bool                     `json:"hasPassword,omitempty"`
	Partition                   string                   `json:"partition,omitempty"`
	SubPartition                string                   `json:"subPartition,omitempty"`
	Tags                        []string                 `json:"tags"`
	TagIDs                      []int64                  `json:"tagIds"`
	CircleID                    string                   `json:"circleId,omitempty"`
	FlairID                     string                   `json:"flairId,omitempty"`
	TemplateValues              map[string]string        `json:"templateValues,omitempty"`
	CircleOnly                  bool                     `json:"circleOnly,omitempty"`
	CirclePinned                bool                     `json:"circlePinned,omitempty"`
	CircleEssence               bool                     `json:"circleEssence,omitempty"`
	CircleEssenceCategory       string                   `json:"circleEssenceCategory,omitempty"`
	CircleLocked                bool                     `json:"circleLocked,omitempty"`
	Circle                      *CircleBadgeDTO          `json:"circle,omitempty"`
	Visibility                  string                   `json:"visibility"`
	RequiredTierID              string                   `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool                     `json:"isTrialPreview"`
	ContainsCommercialPromotion bool                     `json:"containsCommercialPromotion"`
	DisclosureLabel             string                   `json:"disclosureLabel,omitempty"`
	CommercialDisclosure        *CommercialDisclosureDTO `json:"commercialDisclosure,omitempty"`
	Status                      string                   `json:"status"`
	Flagged                     bool                     `json:"flagged,omitempty"`
	RejectReason                string                   `json:"rejectReason,omitempty"`
	AgeRating                   string                   `json:"ageRating"`
	YouthPoolApproved           bool                     `json:"youthPoolApproved"`
	CommentPolicy               CommentPolicyDTO         `json:"commentPolicy"`
	IPRegion                    *IPRegionDTO             `json:"ipRegion,omitempty"`
	CurrentRevision             int                      `json:"currentRevision"`
	HasUnpublishedDraft         bool                     `json:"hasUnpublishedDraft,omitempty"`
	ViewCount                   int64                    `json:"viewCount"`
	ReplyCount                  int64                    `json:"replyCount"`
	AnnotationCount             int64                    `json:"annotationCount"`
	LikeCount                   int64                    `json:"likeCount"`
	CoinCount                   int64                    `json:"coinCount"`
	FavoriteCount               int64                    `json:"favoriteCount"`
	HotScore                    float64                  `json:"hotScore"`
	LastRepliedAt               string                   `json:"lastRepliedAt,omitempty"`
	PublishedAt                 string                   `json:"publishedAt,omitempty"`
	CreatedAt                   string                   `json:"createdAt"`
	UpdatedAt                   string                   `json:"updatedAt"`
}

type ArticleDetailDTO struct {
	ArticleSummaryDTO
	Markdown            string               `json:"markdown"`
	ASTBlocks           []ASTBlockDTO        `json:"astBlocks,omitempty"`
	SanitizedHTML       string               `json:"sanitizedHtml"`
	TOC                 []TOCEntryDTO        `json:"toc"`
	Paragraphs          []ParagraphAnchorDTO `json:"paragraphs"`
	PaywallAfterBlockID string               `json:"paywallAfterBlockId,omitempty"`
	EmbeddedRefs        []EmbedRefDTO        `json:"embeddedRefs"`
	EmbeddedCards       []EmbeddedCardDTO    `json:"embeddedCards"`
	Attachments         []AttachmentDTO      `json:"attachments"`
	Collaborators       []CollaboratorDTO    `json:"collaborators"`
	AccessGate          *AccessGateDTO       `json:"accessGate,omitempty"`
	PublishReviewMode   string               `json:"publishReviewMode,omitempty"`
}

type WorkingDraftDTO struct {
	ArticleID                   string            `json:"articleId"`
	ArticleStatus               string            `json:"articleStatus"`
	ArticleNo                   int64             `json:"articleNo,omitempty"`
	ShortCode                   string            `json:"shortCode,omitempty"`
	DraftVersion                int64             `json:"draftVersion"`
	BaseRevision                int               `json:"baseRevision"`
	Title                       string            `json:"title"`
	Subtitle                    string            `json:"subtitle,omitempty"`
	Summary                     string            `json:"summary"`
	Cover                       string            `json:"cover,omitempty"`
	Format                      string            `json:"format"`
	Markdown                    string            `json:"markdown"`
	ASTBlocks                   []ASTBlockDTO     `json:"astBlocks,omitempty"`
	EmbeddedRefs                []EmbedRefDTO     `json:"embeddedRefs"`
	Partition                   string            `json:"partition,omitempty"`
	SubPartition                string            `json:"subPartition,omitempty"`
	Tags                        []string          `json:"tags"`
	TagIDs                      []int64           `json:"tagIds"`
	CircleID                    string            `json:"circleId,omitempty"`
	FlairID                     string            `json:"flairId,omitempty"`
	TemplateValues              map[string]string `json:"templateValues"`
	CircleOnly                  bool              `json:"circleOnly"`
	Visibility                  string            `json:"visibility"`
	HasPassword                 bool              `json:"hasPassword"`
	RequiredTierID              string            `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool              `json:"isTrialPreview"`
	ContainsCommercialPromotion bool              `json:"containsCommercialPromotion"`
	DisclosureLabel             string            `json:"disclosureLabel,omitempty"`
	AgeRating                   string            `json:"ageRating"`
	CommentPolicy               CommentPolicyDTO  `json:"commentPolicy"`
	ChangeSummary               string            `json:"changeSummary,omitempty"`
	CreatedAt                   string            `json:"createdAt"`
	UpdatedAt                   string            `json:"updatedAt"`
}

type CreateDraftRequest struct {
	Title          string            `json:"title"`
	Subtitle       string            `json:"subtitle"`
	Summary        string            `json:"summary"`
	Cover          string            `json:"cover"`
	Format         string            `json:"format"`
	Markdown       string            `json:"markdown"`
	ASTBlocks      []ASTBlockDTO     `json:"astBlocks"`
	EmbeddedRefs   []EmbedRefDTO     `json:"embeddedRefs"`
	Partition      string            `json:"partition"`
	SubPartition   string            `json:"subPartition"`
	Tags           []string          `json:"tags"`
	TagIDs         []int64           `json:"tagIds,omitempty"`
	CircleID       string            `json:"circleId"`
	FlairID        string            `json:"flairId"`
	TemplateValues map[string]string `json:"templateValues"`
	CircleOnly     bool              `json:"circleOnly"`
	Visibility     string            `json:"visibility"`
	Password       string            `json:"password,omitempty"`
	RequiredTierID string            `json:"requiredTierId,omitempty"`
	IsTrialPreview bool              `json:"isTrialPreview,omitempty"`
	AgeRating      string            `json:"ageRating"`
	CommentPolicy  *CommentPolicyDTO `json:"commentPolicy"`
}

type SaveWorkingDraftRequest struct {
	ExpectedDraftVersion        int64             `json:"expectedDraftVersion"`
	Title                       *string           `json:"title"`
	Subtitle                    *string           `json:"subtitle"`
	Summary                     *string           `json:"summary"`
	Cover                       *string           `json:"cover"`
	Format                      *string           `json:"format"`
	Markdown                    *string           `json:"markdown"`
	ASTBlocks                   *[]ASTBlockDTO    `json:"astBlocks"`
	EmbeddedRefs                *[]EmbedRefDTO    `json:"embeddedRefs"`
	Partition                   *string           `json:"partition"`
	SubPartition                *string           `json:"subPartition"`
	Tags                        *[]string         `json:"tags"`
	TagIDs                      *[]int64          `json:"tagIds"`
	CircleID                    *string           `json:"circleId"`
	FlairID                     *string           `json:"flairId"`
	TemplateValues              map[string]string `json:"templateValues"`
	CircleOnly                  *bool             `json:"circleOnly"`
	Visibility                  *string           `json:"visibility"`
	Password                    *string           `json:"password"`
	ClearPassword               bool              `json:"clearPassword,omitempty"`
	RequiredTierID              *string           `json:"requiredTierId"`
	IsTrialPreview              *bool             `json:"isTrialPreview"`
	ContainsCommercialPromotion *bool             `json:"containsCommercialPromotion"`
	DisclosureLabel             *string           `json:"disclosureLabel"`
	AgeRating                   *string           `json:"ageRating"`
	CommentPolicy               *CommentPolicyDTO `json:"commentPolicy"`
	ChangeSummary               *string           `json:"changeSummary"`
}

type PublishWorkingDraftRequest struct {
	ExpectedDraftVersion int64  `json:"expectedDraftVersion,omitempty"`
	ChangeSummary        string `json:"changeSummary,omitempty"`
}

type CreateArticleRequest struct {
	Title                       string            `json:"title"`
	Subtitle                    string            `json:"subtitle,omitempty"`
	Summary                     string            `json:"summary"`
	Cover                       string            `json:"cover"`
	Format                      string            `json:"format"`
	Markdown                    string            `json:"markdown"`
	ASTBlocks                   []ASTBlockDTO     `json:"astBlocks"`
	EmbeddedRefs                []EmbedRefDTO     `json:"embeddedRefs"`
	Partition                   string            `json:"partition,omitempty"`
	SubPartition                string            `json:"subPartition,omitempty"`
	Tags                        []string          `json:"tags"`
	TagIDs                      []int64           `json:"tagIds,omitempty"`
	CircleID                    string            `json:"circleId,omitempty"`
	FlairID                     string            `json:"flairId,omitempty"`
	TemplateValues              map[string]string `json:"templateValues,omitempty"`
	CircleOnly                  bool              `json:"circleOnly,omitempty"`
	Visibility                  string            `json:"visibility"`
	Password                    string            `json:"password,omitempty"`
	RequiredTierID              string            `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool              `json:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool              `json:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string            `json:"disclosureLabel,omitempty"`
	Status                      string            `json:"status"`
	AgeRating                   string            `json:"ageRating"`
	CommentPolicy               *CommentPolicyDTO `json:"commentPolicy"`
	ChangeSummary               string            `json:"changeSummary"`
}

type UpdateArticleRequest struct {
	Title                       *string           `json:"title"`
	Subtitle                    *string           `json:"subtitle"`
	Summary                     *string           `json:"summary"`
	Cover                       *string           `json:"cover"`
	Format                      *string           `json:"format"`
	Markdown                    *string           `json:"markdown"`
	ASTBlocks                   *[]ASTBlockDTO    `json:"astBlocks"`
	EmbeddedRefs                *[]EmbedRefDTO    `json:"embeddedRefs"`
	Partition                   *string           `json:"partition"`
	SubPartition                *string           `json:"subPartition"`
	Tags                        *[]string         `json:"tags"`
	TagIDs                      *[]int64          `json:"tagIds"`
	CircleID                    *string           `json:"circleId"`
	FlairID                     *string           `json:"flairId"`
	TemplateValues              map[string]string `json:"templateValues"`
	CircleOnly                  *bool             `json:"circleOnly"`
	Visibility                  *string           `json:"visibility"`
	Password                    *string           `json:"password"`
	ClearPassword               bool              `json:"clearPassword,omitempty"`
	RequiredTierID              *string           `json:"requiredTierId"`
	IsTrialPreview              *bool             `json:"isTrialPreview"`
	ContainsCommercialPromotion *bool             `json:"containsCommercialPromotion"`
	DisclosureLabel             *string           `json:"disclosureLabel"`
	Status                      *string           `json:"status"`
	AgeRating                   *string           `json:"ageRating"`
	CommentPolicy               *CommentPolicyDTO `json:"commentPolicy"`
	ChangeSummary               string            `json:"changeSummary"`
}

type UnlockArticleRequest struct {
	Password string `json:"password"`
}

type UnlockArticleResponseDTO struct {
	ArticleID   string `json:"articleId"`
	UnlockToken string `json:"unlockToken"`
	ExpiresAt   string `json:"expiresAt"`
}

type RecordViewResponseDTO struct {
	ArticleID string `json:"articleId"`
	Counted   bool   `json:"counted"`
}

type ImageUploadSessionRequest struct {
	Purpose     string `json:"purpose"`
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes"`
}

type ImageUploadGrantDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
	Purpose   string            `json:"purpose"`
}

type AttachmentUploadSessionRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
}

type AttachmentUploadGrantDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
	Purpose   string            `json:"purpose"`
}

type BindAttachmentRequest struct {
	AssetKey    string `json:"assetKey"`
	Filename    string `json:"filename"`
	MIMEType    string `json:"mimeType"`
	SizeBytes   int64  `json:"sizeBytes"`
	SHA256      string `json:"sha256,omitempty"`
	Description string `json:"description,omitempty"`
	SortOrder   int    `json:"sortOrder,omitempty"`
}

type InviteCollaboratorRequest struct {
	UID       int64  `json:"uid"`
	RoleLabel string `json:"roleLabel"`
	SortOrder int    `json:"sortOrder,omitempty"`
}

type CircleMountRequest struct {
	CircleID       string            `json:"circleId"`
	FlairID        string            `json:"flairId,omitempty"`
	TemplateValues map[string]string `json:"templateValues,omitempty"`
	CircleOnly     bool              `json:"circleOnly,omitempty"`
}

type CircleUnmountRequest struct {
	Reason string `json:"reason,omitempty"`
}

type RevisionSummaryDTO struct {
	ArticleID      string `json:"articleId"`
	RevisionNumber int    `json:"revisionNumber"`
	Title          string `json:"title"`
	Subtitle       string `json:"subtitle,omitempty"`
	Summary        string `json:"summary"`
	Format         string `json:"format"`
	WordCount      int    `json:"wordCount,omitempty"`
	ChangeSummary  string `json:"changeSummary,omitempty"`
	ErrataID       string `json:"errataId,omitempty"`
	CreatedAt      string `json:"createdAt"`
}

type RevisionDetailDTO struct {
	RevisionSummaryDTO
	Markdown  string        `json:"markdown"`
	ASTBlocks []ASTBlockDTO `json:"astBlocks,omitempty"`
}

type RevisionDiffDTO struct {
	ArticleID      string           `json:"articleId"`
	FromRevision   int              `json:"fromRevision"`
	ToRevision     int              `json:"toRevision"`
	TitleChanged   bool             `json:"titleChanged"`
	SummaryChanged bool             `json:"summaryChanged"`
	Segments       []DiffSegmentDTO `json:"segments"`
	Summary        DiffSummaryDTO   `json:"summary"`
}

type CreateErrataRequest struct {
	BlockID          string `json:"blockId,omitempty"`
	ParagraphHash    string `json:"paragraphHash,omitempty"`
	OriginalExcerpt  string `json:"originalExcerpt"`
	SuggestedExcerpt string `json:"suggestedExcerpt"`
	Reason           string `json:"reason"`
}

type AcceptErrataRequest struct {
	Apply         *bool  `json:"apply"`
	ReviewNote    string `json:"reviewNote"`
	ChangeSummary string `json:"changeSummary"`
}

type RejectErrataRequest struct {
	ReviewNote string `json:"reviewNote"`
}

type ErrataDTO struct {
	ErrataID         string         `json:"errataId"`
	ArticleID        string         `json:"articleId"`
	RevisionNumber   int            `json:"revisionNumber"`
	ProposerUID      int64          `json:"proposerUid"`
	Proposer         *AuthorCardDTO `json:"proposer,omitempty"`
	BlockID          string         `json:"blockId,omitempty"`
	ParagraphHash    string         `json:"paragraphHash,omitempty"`
	OriginalExcerpt  string         `json:"originalExcerpt"`
	SuggestedExcerpt string         `json:"suggestedExcerpt"`
	Reason           string         `json:"reason"`
	Status           string         `json:"status"`
	ReviewNote       string         `json:"reviewNote,omitempty"`
	CreatedAt        string         `json:"createdAt"`
	ReviewedAt       string         `json:"reviewedAt,omitempty"`
}

type AcceptErrataResponseDTO struct {
	Errata   ErrataDTO          `json:"errata"`
	Article  ArticleDetailDTO   `json:"article"`
	Revision *RevisionDetailDTO `json:"revision,omitempty"`
}

type CreateAnthologyRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Cover       string `json:"cover"`
	Completed   bool   `json:"completed"`
}

type UpdateAnthologyRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Cover       *string `json:"cover"`
	Completed   *bool   `json:"completed"`
}

type SetAnthologyArticlesRequest struct {
	Items []AnthologyItemInputDTO `json:"items"`
}

type AnthologyItemDTO struct {
	ArticleID    string             `json:"articleId"`
	Order        int                `json:"order"`
	ChapterTitle string             `json:"chapterTitle,omitempty"`
	Article      *ArticleSummaryDTO `json:"article,omitempty"`
}

type AnthologyDTO struct {
	AnthologyID     string             `json:"anthologyId"`
	OwnerUID        int64              `json:"ownerUid"`
	Owner           *AuthorCardDTO     `json:"owner,omitempty"`
	Title           string             `json:"title"`
	Description     string             `json:"description"`
	Cover           string             `json:"cover,omitempty"`
	Completed       bool               `json:"completed"`
	ItemCount       int                `json:"itemCount"`
	Items           []AnthologyItemDTO `json:"items"`
	SubscriberCount int64              `json:"subscriberCount"`
	Subscribed      bool               `json:"subscribed"`
	CreatedAt       string             `json:"createdAt"`
	UpdatedAt       string             `json:"updatedAt"`
}

type SubscriptionStatusDTO struct {
	AnthologyID     string `json:"anthologyId"`
	Subscribed      bool   `json:"subscribed"`
	SubscriberCount int64  `json:"subscriberCount"`
}

type AdminApproveRequest struct {
	YouthPoolApproved *bool `json:"youthPoolApproved"`
}

type AdminRejectRequest struct {
	Reason string `json:"reason"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toAuthorCard(card ProfileCard, found bool) *AuthorCardDTO {
	if !found {
		return nil
	}
	return &AuthorCardDTO{
		UID:      card.UID,
		Username: card.Username,
		Nickname: card.Nickname,
		Avatar:   card.Avatar,
	}
}

func toGalleryImageDTOs(in []api.GalleryImage) []GalleryImageDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]GalleryImageDTO, len(in))
	for i, g := range in {
		out[i] = GalleryImageDTO{
			ImageKey: g.ImageKey,
			Alt:      g.Alt,
			Caption:  g.Caption,
			Width:    g.Width,
			Height:   g.Height,
			BlurHash: g.BlurHash,
		}
	}
	return out
}

func fromGalleryImageDTOs(in []GalleryImageDTO) []api.GalleryImage {
	if len(in) == 0 {
		return nil
	}
	out := make([]api.GalleryImage, len(in))
	for i, g := range in {
		out[i] = api.GalleryImage{
			ImageKey: g.ImageKey,
			Alt:      g.Alt,
			Caption:  g.Caption,
			Width:    g.Width,
			Height:   g.Height,
			BlurHash: g.BlurHash,
		}
	}
	return out
}

func toASTBlockDTOs(in []api.ASTBlock) []ASTBlockDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]ASTBlockDTO, len(in))
	for i, b := range in {
		var rows [][]string
		if len(b.Rows) > 0 {
			rows = make([][]string, len(b.Rows))
			for r := range b.Rows {
				rows[r] = slices.Clone(b.Rows[r])
			}
		}
		out[i] = ASTBlockDTO{
			ID:             b.ID,
			Type:           b.Type,
			Level:          b.Level,
			Text:           b.Text,
			Title:          b.Title,
			Attribution:    b.Attribution,
			Language:       b.Language,
			Filename:       b.Filename,
			HighlightLines: b.HighlightLines,
			ListKind:       b.ListKind,
			Items:          slices.Clone(b.Items),
			Checked:        slices.Clone(b.Checked),
			CalloutKind:    b.CalloutKind,
			Spoiler:        b.Spoiler,
			Headers:        slices.Clone(b.Headers),
			Alignments:     slices.Clone(b.Alignments),
			Rows:           rows,
			ImageKey:       b.ImageKey,
			Caption:        b.Caption,
			Width:          b.Width,
			Height:         b.Height,
			BlurHash:       b.BlurHash,
			Images:         toGalleryImageDTOs(b.Images),
			EmbedKind:      b.EmbedKind,
			EmbedID:        b.EmbedID,
			StartSeconds:   b.StartSeconds,
			AttachmentID:   b.AttachmentID,
			FootnoteID:     b.FootnoteID,
			Children:       toASTBlockDTOs(b.Children),
		}
	}
	return out
}

func fromASTBlockDTOs(in []ASTBlockDTO) []api.ASTBlock {
	if in == nil {
		return nil
	}
	out := make([]api.ASTBlock, len(in))
	for i, b := range in {
		var rows [][]string
		if len(b.Rows) > 0 {
			rows = make([][]string, len(b.Rows))
			for r := range b.Rows {
				rows[r] = slices.Clone(b.Rows[r])
			}
		}
		out[i] = api.ASTBlock{
			ID:             b.ID,
			Type:           b.Type,
			Level:          b.Level,
			Text:           b.Text,
			Title:          b.Title,
			Attribution:    b.Attribution,
			Language:       b.Language,
			Filename:       b.Filename,
			HighlightLines: b.HighlightLines,
			ListKind:       b.ListKind,
			Items:          slices.Clone(b.Items),
			Checked:        slices.Clone(b.Checked),
			CalloutKind:    b.CalloutKind,
			Spoiler:        b.Spoiler,
			Headers:        slices.Clone(b.Headers),
			Alignments:     slices.Clone(b.Alignments),
			Rows:           rows,
			ImageKey:       b.ImageKey,
			Caption:        b.Caption,
			Width:          b.Width,
			Height:         b.Height,
			BlurHash:       b.BlurHash,
			Images:         fromGalleryImageDTOs(b.Images),
			EmbedKind:      b.EmbedKind,
			EmbedID:        b.EmbedID,
			StartSeconds:   b.StartSeconds,
			AttachmentID:   b.AttachmentID,
			FootnoteID:     b.FootnoteID,
			Children:       fromASTBlockDTOs(b.Children),
		}
	}
	return out
}

func toTOCEntryDTOs(in []api.TOCEntry) []TOCEntryDTO {
	out := make([]TOCEntryDTO, len(in))
	for i, e := range in {
		out[i] = TOCEntryDTO{
			ID:      e.ID,
			BlockID: e.BlockID,
			Level:   e.Level,
			Text:    e.Text,
		}
	}
	return out
}

func toParagraphAnchorDTOs(in []api.ParagraphAnchor) []ParagraphAnchorDTO {
	out := make([]ParagraphAnchorDTO, len(in))
	for i, p := range in {
		out[i] = ParagraphAnchorDTO{
			Index:   p.Index,
			BlockID: p.BlockID,
			Hash:    p.Hash,
			Preview: p.Preview,
		}
	}
	return out
}

func toEmbedRefDTOs(in []api.EmbedRef) []EmbedRefDTO {
	out := make([]EmbedRefDTO, len(in))
	for i, r := range in {
		out[i] = EmbedRefDTO{
			Kind:         r.Kind,
			ID:           r.ID,
			StartSeconds: r.StartSeconds,
		}
	}
	return out
}

func fromEmbedRefDTOs(in []EmbedRefDTO) []api.EmbedRef {
	if in == nil {
		return nil
	}
	out := make([]api.EmbedRef, len(in))
	for i, r := range in {
		out[i] = api.EmbedRef{
			Kind:         r.Kind,
			ID:           r.ID,
			StartSeconds: r.StartSeconds,
		}
	}
	return out
}

func toCommentPolicyDTO(in api.CommentPolicy) CommentPolicyDTO {
	return CommentPolicyDTO{
		Mode:          in.Mode,
		MinFollowDays: in.MinFollowDays,
	}
}

func fromCommentPolicyDTO(in CommentPolicyDTO) api.CommentPolicy {
	return api.CommentPolicy{
		Mode:          in.Mode,
		MinFollowDays: in.MinFollowDays,
	}
}

func toIPRegionDTO(in *api.IPRegion) *IPRegionDTO {
	if in == nil {
		return nil
	}
	return &IPRegionDTO{
		CountryCode: in.CountryCode,
		RegionName:  in.RegionName,
	}
}

func toAccessGateDTO(g *api.AccessGate) *AccessGateDTO {
	if g == nil || !g.Locked {
		return nil
	}
	return &AccessGateDTO{
		Locked:                true,
		GateKind:              g.GateKind,
		RequiredTierID:        g.RequiredTierID,
		PreviewBlockCount:     g.PreviewBlockCount,
		HiddenBlockCount:      g.HiddenBlockCount,
		HiddenWordCount:       g.HiddenWordCount,
		HiddenAttachmentCount: g.HiddenAttachmentCount,
	}
}

func toCircleBadgeDTO(c domain.CircleVenueAccess, flairID string) *CircleBadgeDTO {
	if !c.Found || c.CircleID == "" {
		return nil
	}
	return &CircleBadgeDTO{
		CircleID:   c.CircleID,
		Slug:       c.Slug,
		Name:       c.Name,
		Icon:       c.Icon,
		JoinMode:   c.JoinMode,
		FlairID:    flairID,
		FlairName:  c.FlairName,
		FlairColor: c.FlairColor,
	}
}

func toAttachmentDTO(a api.Attachment) AttachmentDTO {
	return AttachmentDTO{
		AttachmentID:  a.AttachmentID,
		ArticleID:     a.ArticleID,
		AssetKey:      a.AssetKey,
		Filename:      a.Filename,
		MIMEType:      a.MIMEType,
		SizeBytes:     a.SizeBytes,
		SHA256:        a.SHA256,
		Description:   a.Description,
		SortOrder:     a.SortOrder,
		DownloadCount: a.DownloadCount,
		CreatedAt:     formatMillis(a.CreatedAt),
	}
}

func toCollaboratorDTO(c api.Collaborator, user *AuthorCardDTO) CollaboratorDTO {
	return CollaboratorDTO{
		ArticleID:   c.ArticleID,
		UID:         c.UID,
		User:        user,
		RoleLabel:   c.RoleLabel,
		SortOrder:   c.SortOrder,
		Status:      c.Status,
		CreatedAt:   formatMillis(c.CreatedAt),
		RespondedAt: formatMillis(c.RespondedAt),
	}
}

func toWorkingDraftDTO(art api.Article, d api.WorkingDraft) WorkingDraftDTO {
	tags := slices.Clone(d.Tags)
	if tags == nil {
		tags = []string{}
	}
	tagIDs := slices.Clone(d.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	vals := maps.Clone(d.TemplateValues)
	if vals == nil {
		vals = map[string]string{}
	}
	refs := toEmbedRefDTOs(d.EmbeddedRefs)
	if refs == nil {
		refs = []EmbedRefDTO{}
	}
	return WorkingDraftDTO{
		ArticleID:                   d.ArticleID,
		ArticleStatus:               art.Status,
		ArticleNo:                   art.ArticleNo,
		ShortCode:                   art.ShortCode,
		DraftVersion:                d.DraftVersion,
		BaseRevision:                d.BaseRevision,
		Title:                       d.Title,
		Subtitle:                    d.Subtitle,
		Summary:                     d.Summary,
		Cover:                       d.Cover,
		Format:                      d.Format,
		Markdown:                    d.Markdown,
		ASTBlocks:                   toASTBlockDTOs(d.ASTBlocks),
		EmbeddedRefs:                refs,
		Partition:                   d.Partition,
		SubPartition:                d.SubPartition,
		Tags:                        tags,
		TagIDs:                      tagIDs,
		CircleID:                    d.CircleID,
		FlairID:                     d.FlairID,
		TemplateValues:              vals,
		CircleOnly:                  d.CircleOnly,
		Visibility:                  d.Visibility,
		HasPassword:                 d.PasswordHash != "",
		RequiredTierID:              d.RequiredTierID,
		IsTrialPreview:              d.IsTrialPreview,
		ContainsCommercialPromotion: d.ContainsCommercialPromotion,
		DisclosureLabel:             d.DisclosureLabel,
		AgeRating:                   d.AgeRating,
		CommentPolicy:               toCommentPolicyDTO(d.CommentPolicy),
		ChangeSummary:               d.ChangeSummary,
		CreatedAt:                   formatMillis(d.CreatedAt),
		UpdatedAt:                   formatMillis(d.UpdatedAt),
	}
}

func toDiffSegmentDTOs(in []diff.Segment) []DiffSegmentDTO {
	out := make([]DiffSegmentDTO, len(in))
	for i, seg := range in {
		out[i] = DiffSegmentDTO{
			Op:   seg.Op,
			Text: seg.Text,
		}
	}
	return out
}

func toDiffSummaryDTO(in diff.Summary) DiffSummaryDTO {
	return DiffSummaryDTO{
		AddedChars:     in.AddedChars,
		RemovedChars:   in.RemovedChars,
		UnchangedChars: in.UnchangedChars,
		AddedLines:     in.AddedLines,
		RemovedLines:   in.RemovedLines,
		ChangeCount:    in.ChangeCount,
	}
}

func resolveCommercialDisclosure(selfFlag bool, selfLabel string, ext WorkDisclosure) *CommercialDisclosureDTO {
	trimmedSelf := strings.TrimSpace(selfLabel)
	if ext.Locked || ext.ContainsCommercialPromotion {
		label := strings.TrimSpace(ext.DisclosureLabel)
		if label == "" {
			label = trimmedSelf
		}
		return &CommercialDisclosureDTO{
			ContainsCommercialPromotion: true,
			DisclosureLabel:             label,
			BrandDealID:                 strings.TrimSpace(ext.BrandDealID),
			BrandName:                   strings.TrimSpace(ext.BrandName),
			Locked:                      ext.Locked,
		}
	}
	if selfFlag || trimmedSelf != "" {
		return &CommercialDisclosureDTO{
			ContainsCommercialPromotion: selfFlag,
			DisclosureLabel:             trimmedSelf,
			Locked:                      false,
		}
	}
	return nil
}

func toArticleSummary(a api.Article, author *AuthorCardDTO, ext ...WorkDisclosure) ArticleSummaryDTO {
	tags := slices.Clone(a.Tags)
	if tags == nil {
		tags = []string{}
	}
	tagIDs := slices.Clone(a.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	var tmpl map[string]string
	if len(a.TemplateValues) > 0 {
		tmpl = maps.Clone(a.TemplateValues)
	}
	var disc WorkDisclosure
	if len(ext) > 0 {
		disc = ext[0]
	}
	dto := ArticleSummaryDTO{
		ArticleID:             a.ArticleID,
		ArticleNo:             a.ArticleNo,
		ShortCode:             a.ShortCode,
		AuthorUID:             a.AuthorUID,
		Author:                author,
		CollaboratorUIDs:      slices.Clone(a.CollaboratorUIDs),
		Title:                 a.Title,
		Subtitle:              a.Subtitle,
		Summary:               a.Summary,
		Cover:                 a.Cover,
		Format:                a.Format,
		WordCount:             a.WordCount,
		ReadingTimeSeconds:    a.ReadingTimeSeconds,
		AttachmentCount:       a.AttachmentCount,
		HasMath:               a.HasMath,
		HasCode:               a.HasCode,
		HasPassword:           a.PasswordHash != "",
		Partition:             a.Partition,
		SubPartition:          a.SubPartition,
		Tags:                  tags,
		TagIDs:                tagIDs,
		CircleID:              a.CircleID,
		FlairID:               a.FlairID,
		TemplateValues:        tmpl,
		CircleOnly:            a.CircleOnly,
		CirclePinned:          a.CirclePinned,
		CircleEssence:         a.CircleEssence,
		CircleEssenceCategory: a.CircleEssenceCategory,
		CircleLocked:          a.CircleLocked,
		Visibility:            a.Visibility,
		RequiredTierID:        a.RequiredTierID,
		IsTrialPreview:        a.IsTrialPreview,
		Status:                a.Status,
		Flagged:               a.Flagged,
		RejectReason:          a.RejectReason,
		AgeRating:             a.AgeRating,
		YouthPoolApproved:     a.YouthPoolApproved,
		CommentPolicy:         toCommentPolicyDTO(a.CommentPolicy),
		IPRegion:              toIPRegionDTO(a.IPRegion),
		CurrentRevision:       a.CurrentRevision,
		HasUnpublishedDraft:   a.HasUnpublishedDraft,
		ViewCount:             a.ViewCount,
		ReplyCount:            a.ReplyCount,
		AnnotationCount:       a.AnnotationCount,
		LikeCount:             a.LikeCount,
		CoinCount:             a.CoinCount,
		FavoriteCount:         a.FavoriteCount,
		HotScore:              a.HotScore,
		LastRepliedAt:         formatMillis(a.LastRepliedAt),
		PublishedAt:           formatMillis(a.PublishedAt),
		CreatedAt:             formatMillis(a.CreatedAt),
		UpdatedAt:             formatMillis(a.UpdatedAt),
	}
	if cd := resolveCommercialDisclosure(a.ContainsCommercialPromotion, a.DisclosureLabel, disc); cd != nil {
		dto.ContainsCommercialPromotion = cd.ContainsCommercialPromotion
		dto.DisclosureLabel = cd.DisclosureLabel
		dto.CommercialDisclosure = cd
	}
	return dto
}

func toArticleDetail(
	a api.Article,
	author *AuthorCardDTO,
	embeddedCards []EmbeddedCardDTO,
	attachments []AttachmentDTO,
	collaborators []CollaboratorDTO,
	circle *CircleBadgeDTO,
	gate *api.AccessGate,
	ext ...WorkDisclosure,
) ArticleDetailDTO {
	if embeddedCards == nil {
		embeddedCards = []EmbeddedCardDTO{}
	}
	if attachments == nil {
		attachments = []AttachmentDTO{}
	}
	if collaborators == nil {
		collaborators = []CollaboratorDTO{}
	}
	sum := toArticleSummary(a, author, ext...)
	sum.Circle = circle
	return ArticleDetailDTO{
		ArticleSummaryDTO:   sum,
		Markdown:            a.Markdown,
		ASTBlocks:           toASTBlockDTOs(a.ASTBlocks),
		SanitizedHTML:       a.SanitizedHTML,
		TOC:                 toTOCEntryDTOs(a.TOC),
		Paragraphs:          toParagraphAnchorDTOs(a.Paragraphs),
		PaywallAfterBlockID: a.PaywallAfterBlockID,
		EmbeddedRefs:        toEmbedRefDTOs(a.EmbeddedRefs),
		EmbeddedCards:       embeddedCards,
		Attachments:         attachments,
		Collaborators:       collaborators,
		AccessGate:          toAccessGateDTO(gate),
	}
}

func toEmbeddedCardDTO(c content.EmbedCard) EmbeddedCardDTO {
	return EmbeddedCardDTO{
		Kind:       c.Kind,
		ID:         c.ID,
		Title:      c.Title,
		Summary:    c.Summary,
		CoverURL:   c.CoverURL,
		AuthorUID:  c.AuthorUID,
		AuthorName: c.AuthorName,
		Available:  c.Available,
		Reason:     c.Reason,
	}
}

func toRevisionSummary(rev api.Revision) RevisionSummaryDTO {
	return RevisionSummaryDTO{
		ArticleID:      rev.ArticleID,
		RevisionNumber: rev.RevisionNumber,
		Title:          rev.Title,
		Subtitle:       rev.Subtitle,
		Summary:        rev.Summary,
		Format:         rev.Format,
		WordCount:      rev.WordCount,
		ChangeSummary:  rev.ChangeSummary,
		ErrataID:       rev.ErrataID,
		CreatedAt:      formatMillis(rev.CreatedAt),
	}
}

func toRevisionDetail(rev api.Revision) RevisionDetailDTO {
	return RevisionDetailDTO{
		RevisionSummaryDTO: toRevisionSummary(rev),
		Markdown:           rev.Markdown,
		ASTBlocks:          toASTBlockDTOs(rev.ASTBlocks),
	}
}

func toErrataDTO(e api.Errata, proposer *AuthorCardDTO) ErrataDTO {
	return ErrataDTO{
		ErrataID:         e.ErrataID,
		ArticleID:        e.ArticleID,
		RevisionNumber:   e.RevisionNumber,
		ProposerUID:      e.ProposerUID,
		Proposer:         proposer,
		BlockID:          e.BlockID,
		ParagraphHash:    e.ParagraphHash,
		OriginalExcerpt:  e.OriginalExcerpt,
		SuggestedExcerpt: e.SuggestedExcerpt,
		Reason:           e.Reason,
		Status:           e.Status,
		ReviewNote:       e.ReviewNote,
		CreatedAt:        formatMillis(e.CreatedAt),
		ReviewedAt:       formatMillis(e.ReviewedAt),
	}
}

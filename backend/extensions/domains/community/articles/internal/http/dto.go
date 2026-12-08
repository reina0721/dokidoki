package httpapi

import (
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/diff"
)

type ASTBlockDTO struct {
	ID        string   `json:"id"`
	Type      string   `json:"type"`
	Level     int      `json:"level,omitempty"`
	Text      string   `json:"text,omitempty"`
	Language  string   `json:"language,omitempty"`
	Items     []string `json:"items,omitempty"`
	ImageKey  string   `json:"imageKey,omitempty"`
	EmbedKind string   `json:"embedKind,omitempty"`
	EmbedID   string   `json:"embedId,omitempty"`
}

type TOCEntryDTO struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}

type ParagraphAnchorDTO struct {
	Index   int    `json:"index"`
	Hash    string `json:"hash"`
	Preview string `json:"preview"`
}

type EmbedRefDTO struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type CommentPolicyDTO struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays,omitempty"`
}

type IPRegionDTO struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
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
	AuthorUID                   int64                    `json:"authorUid"`
	Author                      *AuthorCardDTO           `json:"author,omitempty"`
	Title                       string                   `json:"title"`
	Summary                     string                   `json:"summary"`
	Cover                       string                   `json:"cover,omitempty"`
	Format                      string                   `json:"format"`
	WordCount                   int                      `json:"wordCount"`
	ReadingTimeSeconds          int                      `json:"readingTimeSeconds"`
	Tags                        []string                 `json:"tags"`
	TagIDs                      []int64                  `json:"tagIds"`
	Visibility                  string                   `json:"visibility"`
	RequiredTierID              string                   `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool                     `json:"isTrialPreview"`
	ContainsCommercialPromotion bool                     `json:"containsCommercialPromotion"`
	DisclosureLabel             string                   `json:"disclosureLabel,omitempty"`
	CommercialDisclosure        *CommercialDisclosureDTO `json:"commercialDisclosure,omitempty"`
	Status                      string                   `json:"status"`
	RejectReason                string                   `json:"rejectReason,omitempty"`
	AgeRating                   string                   `json:"ageRating"`
	YouthPoolApproved           bool                     `json:"youthPoolApproved"`
	CommentPolicy               CommentPolicyDTO         `json:"commentPolicy"`
	IPRegion                    *IPRegionDTO             `json:"ipRegion,omitempty"`
	CurrentRevision             int                      `json:"currentRevision"`
	ViewCount                   int64                    `json:"viewCount"`
	CreatedAt                   string                   `json:"createdAt"`
	UpdatedAt                   string                   `json:"updatedAt"`
}

type ArticleDetailDTO struct {
	ArticleSummaryDTO
	Markdown      string               `json:"markdown"`
	ASTBlocks     []ASTBlockDTO        `json:"astBlocks,omitempty"`
	SanitizedHTML string               `json:"sanitizedHtml"`
	TOC           []TOCEntryDTO        `json:"toc"`
	Paragraphs    []ParagraphAnchorDTO `json:"paragraphs"`
	EmbeddedRefs  []EmbedRefDTO        `json:"embeddedRefs"`
	EmbeddedCards []EmbeddedCardDTO    `json:"embeddedCards"`
}

type CreateArticleRequest struct {
	Title                       string            `json:"title"`
	Summary                     string            `json:"summary"`
	Cover                       string            `json:"cover"`
	Format                      string            `json:"format"`
	Markdown                    string            `json:"markdown"`
	ASTBlocks                   []ASTBlockDTO     `json:"astBlocks"`
	EmbeddedRefs                []EmbedRefDTO     `json:"embeddedRefs"`
	Tags                        []string          `json:"tags"`
	TagIDs                      []int64           `json:"tagIds,omitempty"`
	Visibility                  string            `json:"visibility"`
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
	Summary                     *string           `json:"summary"`
	Cover                       *string           `json:"cover"`
	Format                      *string           `json:"format"`
	Markdown                    *string           `json:"markdown"`
	ASTBlocks                   *[]ASTBlockDTO    `json:"astBlocks"`
	EmbeddedRefs                *[]EmbedRefDTO    `json:"embeddedRefs"`
	Tags                        *[]string         `json:"tags"`
	TagIDs                      *[]int64          `json:"tagIds"`
	Visibility                  *string           `json:"visibility"`
	RequiredTierID              *string           `json:"requiredTierId"`
	IsTrialPreview              *bool             `json:"isTrialPreview"`
	ContainsCommercialPromotion *bool             `json:"containsCommercialPromotion"`
	DisclosureLabel             *string           `json:"disclosureLabel"`
	Status                      *string           `json:"status"`
	AgeRating                   *string           `json:"ageRating"`
	CommentPolicy               *CommentPolicyDTO `json:"commentPolicy"`
	ChangeSummary               string            `json:"changeSummary"`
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

type RevisionSummaryDTO struct {
	ArticleID      string `json:"articleId"`
	RevisionNumber int    `json:"revisionNumber"`
	Title          string `json:"title"`
	Summary        string `json:"summary"`
	Format         string `json:"format"`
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
	ParagraphHash    string `json:"paragraphHash"`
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

func toASTBlockDTOs(in []api.ASTBlock) []ASTBlockDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]ASTBlockDTO, len(in))
	for i, b := range in {
		out[i] = ASTBlockDTO{
			ID:        b.ID,
			Type:      b.Type,
			Level:     b.Level,
			Text:      b.Text,
			Language:  b.Language,
			Items:     slices.Clone(b.Items),
			ImageKey:  b.ImageKey,
			EmbedKind: b.EmbedKind,
			EmbedID:   b.EmbedID,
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
		out[i] = api.ASTBlock{
			ID:        b.ID,
			Type:      b.Type,
			Level:     b.Level,
			Text:      b.Text,
			Language:  b.Language,
			Items:     slices.Clone(b.Items),
			ImageKey:  b.ImageKey,
			EmbedKind: b.EmbedKind,
			EmbedID:   b.EmbedID,
		}
	}
	return out
}

func toTOCEntryDTOs(in []api.TOCEntry) []TOCEntryDTO {
	out := make([]TOCEntryDTO, len(in))
	for i, e := range in {
		out[i] = TOCEntryDTO{
			ID:    e.ID,
			Level: e.Level,
			Text:  e.Text,
		}
	}
	return out
}

func toParagraphAnchorDTOs(in []api.ParagraphAnchor) []ParagraphAnchorDTO {
	out := make([]ParagraphAnchorDTO, len(in))
	for i, p := range in {
		out[i] = ParagraphAnchorDTO{
			Index:   p.Index,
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
			Kind: r.Kind,
			ID:   r.ID,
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
			Kind: r.Kind,
			ID:   r.ID,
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
	tags := a.Tags
	if tags == nil {
		tags = []string{}
	}
	tagIDs := slices.Clone(a.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	var disc WorkDisclosure
	if len(ext) > 0 {
		disc = ext[0]
	}
	dto := ArticleSummaryDTO{
		ArticleID:          a.ArticleID,
		AuthorUID:          a.AuthorUID,
		Author:             author,
		Title:              a.Title,
		Summary:            a.Summary,
		Cover:              a.Cover,
		Format:             a.Format,
		WordCount:          a.WordCount,
		ReadingTimeSeconds: a.ReadingTimeSeconds,
		Tags:               tags,
		TagIDs:             tagIDs,
		Visibility:         a.Visibility,
		RequiredTierID:     a.RequiredTierID,
		IsTrialPreview:     a.IsTrialPreview,
		Status:             a.Status,
		RejectReason:       a.RejectReason,
		AgeRating:          a.AgeRating,
		YouthPoolApproved:  a.YouthPoolApproved,
		CommentPolicy:      toCommentPolicyDTO(a.CommentPolicy),
		IPRegion:           toIPRegionDTO(a.IPRegion),
		CurrentRevision:    a.CurrentRevision,
		ViewCount:          a.ViewCount,
		CreatedAt:          formatMillis(a.CreatedAt),
		UpdatedAt:          formatMillis(a.UpdatedAt),
	}
	if cd := resolveCommercialDisclosure(a.ContainsCommercialPromotion, a.DisclosureLabel, disc); cd != nil {
		dto.ContainsCommercialPromotion = cd.ContainsCommercialPromotion
		dto.DisclosureLabel = cd.DisclosureLabel
		dto.CommercialDisclosure = cd
	}
	return dto
}

func toArticleDetail(a api.Article, author *AuthorCardDTO, embeddedCards []EmbeddedCardDTO, ext ...WorkDisclosure) ArticleDetailDTO {
	if embeddedCards == nil {
		embeddedCards = []EmbeddedCardDTO{}
	}
	return ArticleDetailDTO{
		ArticleSummaryDTO: toArticleSummary(a, author, ext...),
		Markdown:          a.Markdown,
		ASTBlocks:         toASTBlockDTOs(a.ASTBlocks),
		SanitizedHTML:     a.SanitizedHTML,
		TOC:               toTOCEntryDTOs(a.TOC),
		Paragraphs:        toParagraphAnchorDTOs(a.Paragraphs),
		EmbeddedRefs:      toEmbedRefDTOs(a.EmbeddedRefs),
		EmbeddedCards:     embeddedCards,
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
		Summary:        rev.Summary,
		Format:         rev.Format,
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

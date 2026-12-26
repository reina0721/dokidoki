package store

import (
	"maps"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/shortcode"
)

type galleryImageDoc struct {
	ImageKey string `store:"imageKey"`
	Alt      string `store:"alt,omitempty"`
	Caption  string `store:"caption,omitempty"`
	Width    int    `store:"width,omitempty"`
	Height   int    `store:"height,omitempty"`
	BlurHash string `store:"blurHash,omitempty"`
}

type astBlockDoc struct {
	ID             string            `store:"id"`
	Type           string            `store:"type"`
	Level          int               `store:"level,omitempty"`
	Text           string            `store:"text,omitempty"`
	Title          string            `store:"title,omitempty"`
	Attribution    string            `store:"attribution,omitempty"`
	Language       string            `store:"language,omitempty"`
	Filename       string            `store:"filename,omitempty"`
	HighlightLines string            `store:"highlightLines,omitempty"`
	ListKind       string            `store:"listKind,omitempty"`
	Items          []string          `store:"items,omitempty"`
	Checked        []bool            `store:"checked,omitempty"`
	CalloutKind    string            `store:"calloutKind,omitempty"`
	Spoiler        bool              `store:"spoiler,omitempty"`
	Headers        []string          `store:"headers,omitempty"`
	Alignments     []string          `store:"alignments,omitempty"`
	Rows           [][]string        `store:"rows,omitempty"`
	ImageKey       string            `store:"imageKey,omitempty"`
	Caption        string            `store:"caption,omitempty"`
	Width          int               `store:"width,omitempty"`
	Height         int               `store:"height,omitempty"`
	BlurHash       string            `store:"blurHash,omitempty"`
	Images         []galleryImageDoc `store:"images,omitempty"`
	EmbedKind      string            `store:"embedKind,omitempty"`
	EmbedID        string            `store:"embedId,omitempty"`
	StartSeconds   int               `store:"startSeconds,omitempty"`
	AttachmentID   string            `store:"attachmentId,omitempty"`
	FootnoteID     string            `store:"footnoteId,omitempty"`
	Children       []astBlockDoc     `store:"children,omitempty"`
}

type tocEntryDoc struct {
	ID      string `store:"id"`
	BlockID string `store:"blockId,omitempty"`
	Level   int    `store:"level"`
	Text    string `store:"text"`
}

type paragraphAnchorDoc struct {
	Index   int    `store:"index"`
	BlockID string `store:"blockId,omitempty"`
	Hash    string `store:"hash"`
	Preview string `store:"preview"`
}

type embedRefDoc struct {
	Kind         string `store:"kind"`
	ID           string `store:"id"`
	StartSeconds int    `store:"startSeconds,omitempty"`
}

type commentPolicyDoc struct {
	Mode          string `store:"mode"`
	MinFollowDays int    `store:"minFollowDays,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `store:"countryCode,omitempty"`
	RegionName  string `store:"regionName,omitempty"`
}

type articleDoc struct {
	ArticleID                   string               `store:"articleId"`
	ArticleNo                   int64                `store:"articleNo"`
	AuthorAccountID             string               `store:"authorAccountId"`
	AuthorUID                   int64                `store:"authorUid"`
	CollaboratorAccountIDs      []string             `store:"collaboratorAccountIds,omitempty"`
	CollaboratorUIDs            []int64              `store:"collaboratorUids,omitempty"`
	Title                       string               `store:"title"`
	Subtitle                    string               `store:"subtitle,omitempty"`
	Summary                     string               `store:"summary"`
	Cover                       string               `store:"cover,omitempty"`
	Format                      string               `store:"format"`
	Markdown                    string               `store:"markdown"`
	ASTBlocks                   []astBlockDoc        `store:"astBlocks,omitempty"`
	SanitizedHTML               string               `store:"sanitizedHtml"`
	TOC                         []tocEntryDoc        `store:"toc"`
	Paragraphs                  []paragraphAnchorDoc `store:"paragraphs"`
	PaywallAfterBlockID         string               `store:"paywallAfterBlockId,omitempty"`
	WordCount                   int                  `store:"wordCount"`
	ReadingTimeSeconds          int                  `store:"readingTimeSeconds"`
	EmbeddedRefs                []embedRefDoc        `store:"embeddedRefs"`
	ImageKeys                   []string             `store:"imageKeys,omitempty"`
	AttachmentCount             int                  `store:"attachmentCount"`
	HasMath                     bool                 `store:"hasMath,omitempty"`
	HasCode                     bool                 `store:"hasCode,omitempty"`
	Partition                   string               `store:"partition"`
	SubPartition                string               `store:"subPartition,omitempty"`
	Tags                        []string             `store:"tags"`
	TagIDs                      []int64              `store:"tagIds,omitempty"`
	CircleID                    string               `store:"circleId"`
	FlairID                     string               `store:"flairId"`
	TemplateValues              map[string]string    `store:"templateValues,omitempty"`
	CircleOnly                  bool                 `store:"circleOnly"`
	CirclePinned                bool                 `store:"circlePinned"`
	CircleEssence               bool                 `store:"circleEssence"`
	CircleEssenceCategory       string               `store:"circleEssenceCategory,omitempty"`
	CircleLocked                bool                 `store:"circleLocked"`
	Visibility                  string               `store:"visibility"`
	PasswordHash                string               `store:"passwordHash,omitempty"`
	RequiredTierID              string               `store:"requiredTierId,omitempty"`
	IsTrialPreview              bool                 `store:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool                 `store:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string               `store:"disclosureLabel,omitempty"`
	Status                      string               `store:"status"`
	Flagged                     bool                 `store:"flagged"`
	RejectReason                string               `store:"rejectReason,omitempty"`
	AgeRating                   string               `store:"ageRating"`
	YouthPoolApproved           bool                 `store:"youthPoolApproved"`
	CommentPolicy               commentPolicyDoc     `store:"commentPolicy"`
	IPRegion                    *ipRegionDoc         `store:"ipRegion,omitempty"`
	CurrentRevision             int                  `store:"currentRevision"`
	HasUnpublishedDraft         bool                 `store:"hasUnpublishedDraft,omitempty"`
	ViewCount                   int64                `store:"viewCount"`
	ReplyCount                  int64                `store:"replyCount"`
	AnnotationCount             int64                `store:"annotationCount"`
	LikeCount                   int64                `store:"likeCount"`
	CoinCount                   int64                `store:"coinCount"`
	FavoriteCount               int64                `store:"favoriteCount"`
	HotScore                    float64              `store:"hotScore"`
	LastRepliedAt               int64                `store:"lastRepliedAt"`
	PublishedAt                 int64                `store:"publishedAt"`
	CreatedAt                   int64                `store:"createdAt"`
	UpdatedAt                   int64                `store:"updatedAt"`
}

type workingDraftDoc struct {
	ArticleID                   string            `store:"articleId"`
	AuthorAccountID             string            `store:"authorAccountId"`
	AuthorUID                   int64             `store:"authorUid"`
	DraftVersion                int64             `store:"draftVersion"`
	BaseRevision                int               `store:"baseRevision"`
	Title                       string            `store:"title"`
	Subtitle                    string            `store:"subtitle,omitempty"`
	Summary                     string            `store:"summary"`
	Cover                       string            `store:"cover,omitempty"`
	Format                      string            `store:"format"`
	Markdown                    string            `store:"markdown"`
	ASTBlocks                   []astBlockDoc     `store:"astBlocks,omitempty"`
	EmbeddedRefs                []embedRefDoc     `store:"embeddedRefs,omitempty"`
	Partition                   string            `store:"partition,omitempty"`
	SubPartition                string            `store:"subPartition,omitempty"`
	Tags                        []string          `store:"tags,omitempty"`
	TagIDs                      []int64           `store:"tagIds,omitempty"`
	CircleID                    string            `store:"circleId,omitempty"`
	FlairID                     string            `store:"flairId,omitempty"`
	TemplateValues              map[string]string `store:"templateValues,omitempty"`
	CircleOnly                  bool              `store:"circleOnly,omitempty"`
	Visibility                  string            `store:"visibility"`
	PasswordHash                string            `store:"passwordHash,omitempty"`
	RequiredTierID              string            `store:"requiredTierId,omitempty"`
	IsTrialPreview              bool              `store:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool              `store:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string            `store:"disclosureLabel,omitempty"`
	AgeRating                   string            `store:"ageRating"`
	CommentPolicy               commentPolicyDoc  `store:"commentPolicy"`
	ChangeSummary               string            `store:"changeSummary,omitempty"`
	CreatedAt                   int64             `store:"createdAt"`
	UpdatedAt                   int64             `store:"updatedAt"`
}

type removedArticleDoc struct {
	Article      articleDoc `store:",inline"`
	DeletedAt    int64      `store:"deletedAt"`
	DeletedBy    string     `store:"deletedBy"`
	DeleteReason string     `store:"deleteReason,omitempty"`
}

type revisionDoc struct {
	ArticleID       string        `store:"articleId"`
	RevisionNumber  int           `store:"revisionNumber"`
	Title           string        `store:"title"`
	Subtitle        string        `store:"subtitle,omitempty"`
	Summary         string        `store:"summary"`
	Format          string        `store:"format"`
	Markdown        string        `store:"markdown"`
	ASTBlocks       []astBlockDoc `store:"astBlocks,omitempty"`
	WordCount       int           `store:"wordCount,omitempty"`
	ChangeSummary   string        `store:"changeSummary,omitempty"`
	EditorAccountID string        `store:"editorAccountId"`
	ErrataID        string        `store:"errataId,omitempty"`
	CreatedAt       int64         `store:"createdAt"`
}

type errataDoc struct {
	ErrataID          string `store:"errataId"`
	ArticleID         string `store:"articleId"`
	RevisionNumber    int    `store:"revisionNumber"`
	ProposerAccountID string `store:"proposerAccountId"`
	ProposerUID       int64  `store:"proposerUid"`
	BlockID           string `store:"blockId,omitempty"`
	ParagraphHash     string `store:"paragraphHash,omitempty"`
	OriginalExcerpt   string `store:"originalExcerpt"`
	SuggestedExcerpt  string `store:"suggestedExcerpt"`
	Reason            string `store:"reason"`
	Status            string `store:"status"`
	ReviewNote        string `store:"reviewNote,omitempty"`
	ReviewedBy        string `store:"reviewedBy,omitempty"`
	CreatedAt         int64  `store:"createdAt"`
	ReviewedAt        int64  `store:"reviewedAt,omitempty"`
}

type collaboratorDoc struct {
	ArticleID   string `store:"articleId"`
	AccountID   string `store:"accountId"`
	UID         int64  `store:"uid"`
	RoleLabel   string `store:"roleLabel"`
	SortOrder   int    `store:"sortOrder"`
	Status      string `store:"status"`
	InvitedBy   string `store:"invitedBy"`
	CreatedAt   int64  `store:"createdAt"`
	RespondedAt int64  `store:"respondedAt,omitempty"`
}

type attachmentDoc struct {
	AttachmentID      string `store:"attachmentId"`
	ArticleID         string `store:"articleId"`
	UploaderAccountID string `store:"uploaderAccountId"`
	AssetKey          string `store:"assetKey"`
	Filename          string `store:"filename"`
	MIMEType          string `store:"mimeType"`
	SizeBytes         int64  `store:"sizeBytes"`
	SHA256            string `store:"sha256"`
	Description       string `store:"description,omitempty"`
	SortOrder         int    `store:"sortOrder"`
	DownloadCount     int64  `store:"downloadCount"`
	CreatedAt         int64  `store:"createdAt"`
}

type anthologyItemDoc struct {
	ArticleID    string `store:"articleId"`
	Order        int    `store:"order"`
	ChapterTitle string `store:"chapterTitle,omitempty"`
}

type anthologyDoc struct {
	AnthologyID     string             `store:"anthologyId"`
	OwnerAccountID  string             `store:"ownerAccountId"`
	OwnerUID        int64              `store:"ownerUid"`
	Title           string             `store:"title"`
	Description     string             `store:"description"`
	Cover           string             `store:"cover,omitempty"`
	Completed       bool               `store:"completed"`
	Items           []anthologyItemDoc `store:"items"`
	SubscriberCount int64              `store:"subscriberCount"`
	CreatedAt       int64              `store:"createdAt"`
	UpdatedAt       int64              `store:"updatedAt"`
}

type anthologySubscriptionDoc struct {
	AnthologyID  string `store:"anthologyId"`
	AccountID    string `store:"accountId"`
	SubscribedAt int64  `store:"subscribedAt"`
}

func toGalleryImageDocs(in []api.GalleryImage) []galleryImageDoc {
	if len(in) == 0 {
		return nil
	}
	out := make([]galleryImageDoc, len(in))
	for i, gi := range in {
		out[i] = galleryImageDoc{
			ImageKey: gi.ImageKey,
			Alt:      gi.Alt,
			Caption:  gi.Caption,
			Width:    gi.Width,
			Height:   gi.Height,
			BlurHash: gi.BlurHash,
		}
	}
	return out
}

func fromGalleryImageDocs(in []galleryImageDoc) []api.GalleryImage {
	if len(in) == 0 {
		return nil
	}
	out := make([]api.GalleryImage, len(in))
	for i, gi := range in {
		out[i] = api.GalleryImage{
			ImageKey: gi.ImageKey,
			Alt:      gi.Alt,
			Caption:  gi.Caption,
			Width:    gi.Width,
			Height:   gi.Height,
			BlurHash: gi.BlurHash,
		}
	}
	return out
}

func toASTBlockDocs(in []api.ASTBlock) []astBlockDoc {
	if in == nil {
		return nil
	}
	out := make([]astBlockDoc, len(in))
	for i, b := range in {
		var rows [][]string
		if len(b.Rows) > 0 {
			rows = make([][]string, len(b.Rows))
			for r := range b.Rows {
				rows[r] = slices.Clone(b.Rows[r])
			}
		}
		out[i] = astBlockDoc{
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
			Images:         toGalleryImageDocs(b.Images),
			EmbedKind:      b.EmbedKind,
			EmbedID:        b.EmbedID,
			StartSeconds:   b.StartSeconds,
			AttachmentID:   b.AttachmentID,
			FootnoteID:     b.FootnoteID,
			Children:       toASTBlockDocs(b.Children),
		}
	}
	return out
}

func fromASTBlockDocs(in []astBlockDoc) []api.ASTBlock {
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
			Images:         fromGalleryImageDocs(b.Images),
			EmbedKind:      b.EmbedKind,
			EmbedID:        b.EmbedID,
			StartSeconds:   b.StartSeconds,
			AttachmentID:   b.AttachmentID,
			FootnoteID:     b.FootnoteID,
			Children:       fromASTBlockDocs(b.Children),
		}
	}
	return out
}

func toTOCEntryDocs(in []api.TOCEntry) []tocEntryDoc {
	if in == nil {
		return nil
	}
	out := make([]tocEntryDoc, len(in))
	for i, e := range in {
		out[i] = tocEntryDoc{
			ID:      e.ID,
			BlockID: e.BlockID,
			Level:   e.Level,
			Text:    e.Text,
		}
	}
	return out
}

func fromTOCEntryDocs(in []tocEntryDoc) []api.TOCEntry {
	if in == nil {
		return nil
	}
	out := make([]api.TOCEntry, len(in))
	for i, e := range in {
		out[i] = api.TOCEntry{
			ID:      e.ID,
			BlockID: e.BlockID,
			Level:   e.Level,
			Text:    e.Text,
		}
	}
	return out
}

func toParagraphAnchorDocs(in []api.ParagraphAnchor) []paragraphAnchorDoc {
	if in == nil {
		return nil
	}
	out := make([]paragraphAnchorDoc, len(in))
	for i, p := range in {
		out[i] = paragraphAnchorDoc{
			Index:   p.Index,
			BlockID: p.BlockID,
			Hash:    p.Hash,
			Preview: p.Preview,
		}
	}
	return out
}

func fromParagraphAnchorDocs(in []paragraphAnchorDoc) []api.ParagraphAnchor {
	if in == nil {
		return nil
	}
	out := make([]api.ParagraphAnchor, len(in))
	for i, p := range in {
		out[i] = api.ParagraphAnchor{
			Index:   p.Index,
			BlockID: p.BlockID,
			Hash:    p.Hash,
			Preview: p.Preview,
		}
	}
	return out
}

func toEmbedRefDocs(in []api.EmbedRef) []embedRefDoc {
	if in == nil {
		return nil
	}
	out := make([]embedRefDoc, len(in))
	for i, r := range in {
		out[i] = embedRefDoc{
			Kind:         r.Kind,
			ID:           r.ID,
			StartSeconds: r.StartSeconds,
		}
	}
	return out
}

func fromEmbedRefDocs(in []embedRefDoc) []api.EmbedRef {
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

func toCommentPolicyDoc(in api.CommentPolicy) commentPolicyDoc {
	return commentPolicyDoc{
		Mode:          in.Mode,
		MinFollowDays: in.MinFollowDays,
	}
}

func fromCommentPolicyDoc(in commentPolicyDoc) api.CommentPolicy {
	return api.CommentPolicy{
		Mode:          in.Mode,
		MinFollowDays: in.MinFollowDays,
	}
}

func toIPRegionDoc(in *api.IPRegion) *ipRegionDoc {
	if in == nil {
		return nil
	}
	return &ipRegionDoc{
		CountryCode: in.CountryCode,
		RegionName:  in.RegionName,
	}
}

func fromIPRegionDoc(in *ipRegionDoc) *api.IPRegion {
	if in == nil {
		return nil
	}
	return &api.IPRegion{
		CountryCode: in.CountryCode,
		RegionName:  in.RegionName,
	}
}

func toArticleDoc(a api.Article) articleDoc {
	publishedAt := a.PublishedAt
	if publishedAt == 0 && a.Status == api.StatusPublished {
		publishedAt = a.CreatedAt
	}
	lastRepliedAt := a.LastRepliedAt
	if lastRepliedAt == 0 {
		if publishedAt > 0 {
			lastRepliedAt = publishedAt
		} else {
			lastRepliedAt = a.CreatedAt
		}
	}
	return articleDoc{
		ArticleID:                   a.ArticleID,
		ArticleNo:                   a.ArticleNo,
		AuthorAccountID:             a.AuthorAccountID,
		AuthorUID:                   a.AuthorUID,
		CollaboratorAccountIDs:      slices.Clone(a.CollaboratorAccountIDs),
		CollaboratorUIDs:            slices.Clone(a.CollaboratorUIDs),
		Title:                       a.Title,
		Subtitle:                    a.Subtitle,
		Summary:                     a.Summary,
		Cover:                       a.Cover,
		Format:                      a.Format,
		Markdown:                    a.Markdown,
		ASTBlocks:                   toASTBlockDocs(a.ASTBlocks),
		SanitizedHTML:               a.SanitizedHTML,
		TOC:                         toTOCEntryDocs(a.TOC),
		Paragraphs:                  toParagraphAnchorDocs(a.Paragraphs),
		PaywallAfterBlockID:         a.PaywallAfterBlockID,
		WordCount:                   a.WordCount,
		ReadingTimeSeconds:          a.ReadingTimeSeconds,
		EmbeddedRefs:                toEmbedRefDocs(a.EmbeddedRefs),
		ImageKeys:                   slices.Clone(a.ImageKeys),
		AttachmentCount:             a.AttachmentCount,
		HasMath:                     a.HasMath,
		HasCode:                     a.HasCode,
		Partition:                   a.Partition,
		SubPartition:                a.SubPartition,
		Tags:                        slices.Clone(a.Tags),
		TagIDs:                      slices.Clone(a.TagIDs),
		CircleID:                    a.CircleID,
		FlairID:                     a.FlairID,
		TemplateValues:              maps.Clone(a.TemplateValues),
		CircleOnly:                  a.CircleOnly,
		CirclePinned:                a.CirclePinned,
		CircleEssence:               a.CircleEssence,
		CircleEssenceCategory:       a.CircleEssenceCategory,
		CircleLocked:                a.CircleLocked,
		Visibility:                  a.Visibility,
		PasswordHash:                a.PasswordHash,
		RequiredTierID:              a.RequiredTierID,
		IsTrialPreview:              a.IsTrialPreview,
		ContainsCommercialPromotion: a.ContainsCommercialPromotion,
		DisclosureLabel:             a.DisclosureLabel,
		Status:                      a.Status,
		Flagged:                     a.Flagged,
		RejectReason:                a.RejectReason,
		AgeRating:                   a.AgeRating,
		YouthPoolApproved:           a.YouthPoolApproved,
		CommentPolicy:               toCommentPolicyDoc(a.CommentPolicy),
		IPRegion:                    toIPRegionDoc(a.IPRegion),
		CurrentRevision:             a.CurrentRevision,
		HasUnpublishedDraft:         a.HasUnpublishedDraft,
		ViewCount:                   a.ViewCount,
		ReplyCount:                  a.ReplyCount,
		AnnotationCount:             a.AnnotationCount,
		LikeCount:                   a.LikeCount,
		CoinCount:                   a.CoinCount,
		FavoriteCount:               a.FavoriteCount,
		HotScore:                    a.HotScore,
		LastRepliedAt:               lastRepliedAt,
		PublishedAt:                 publishedAt,
		CreatedAt:                   a.CreatedAt,
		UpdatedAt:                   a.UpdatedAt,
	}
}

func fromArticleDoc(d articleDoc) api.Article {
	return api.Article{
		ArticleID:                   d.ArticleID,
		ArticleNo:                   d.ArticleNo,
		ShortCode:                   shortcode.MustEncode(d.ArticleNo),
		AuthorAccountID:             d.AuthorAccountID,
		AuthorUID:                   d.AuthorUID,
		CollaboratorAccountIDs:      slices.Clone(d.CollaboratorAccountIDs),
		CollaboratorUIDs:            slices.Clone(d.CollaboratorUIDs),
		Title:                       d.Title,
		Subtitle:                    d.Subtitle,
		Summary:                     d.Summary,
		Cover:                       d.Cover,
		Format:                      d.Format,
		Markdown:                    d.Markdown,
		ASTBlocks:                   fromASTBlockDocs(d.ASTBlocks),
		SanitizedHTML:               d.SanitizedHTML,
		TOC:                         fromTOCEntryDocs(d.TOC),
		Paragraphs:                  fromParagraphAnchorDocs(d.Paragraphs),
		PaywallAfterBlockID:         d.PaywallAfterBlockID,
		WordCount:                   d.WordCount,
		ReadingTimeSeconds:          d.ReadingTimeSeconds,
		EmbeddedRefs:                fromEmbedRefDocs(d.EmbeddedRefs),
		ImageKeys:                   slices.Clone(d.ImageKeys),
		AttachmentCount:             d.AttachmentCount,
		HasMath:                     d.HasMath,
		HasCode:                     d.HasCode,
		Partition:                   d.Partition,
		SubPartition:                d.SubPartition,
		Tags:                        slices.Clone(d.Tags),
		TagIDs:                      slices.Clone(d.TagIDs),
		CircleID:                    d.CircleID,
		FlairID:                     d.FlairID,
		TemplateValues:              maps.Clone(d.TemplateValues),
		CircleOnly:                  d.CircleOnly,
		CirclePinned:                d.CirclePinned,
		CircleEssence:               d.CircleEssence,
		CircleEssenceCategory:       d.CircleEssenceCategory,
		CircleLocked:                d.CircleLocked,
		Visibility:                  d.Visibility,
		PasswordHash:                d.PasswordHash,
		RequiredTierID:              d.RequiredTierID,
		IsTrialPreview:              d.IsTrialPreview,
		ContainsCommercialPromotion: d.ContainsCommercialPromotion,
		DisclosureLabel:             d.DisclosureLabel,
		Status:                      d.Status,
		Flagged:                     d.Flagged,
		RejectReason:                d.RejectReason,
		AgeRating:                   d.AgeRating,
		YouthPoolApproved:           d.YouthPoolApproved,
		CommentPolicy:               fromCommentPolicyDoc(d.CommentPolicy),
		IPRegion:                    fromIPRegionDoc(d.IPRegion),
		CurrentRevision:             d.CurrentRevision,
		HasUnpublishedDraft:         d.HasUnpublishedDraft,
		ViewCount:                   d.ViewCount,
		ReplyCount:                  d.ReplyCount,
		AnnotationCount:             d.AnnotationCount,
		LikeCount:                   d.LikeCount,
		CoinCount:                   d.CoinCount,
		FavoriteCount:               d.FavoriteCount,
		HotScore:                    d.HotScore,
		LastRepliedAt:               d.LastRepliedAt,
		PublishedAt:                 d.PublishedAt,
		CreatedAt:                   d.CreatedAt,
		UpdatedAt:                   d.UpdatedAt,
	}
}

func toWorkingDraftDoc(w api.WorkingDraft) workingDraftDoc {
	return workingDraftDoc{
		ArticleID:                   w.ArticleID,
		AuthorAccountID:             w.AuthorAccountID,
		AuthorUID:                   w.AuthorUID,
		DraftVersion:                w.DraftVersion,
		BaseRevision:                w.BaseRevision,
		Title:                       w.Title,
		Subtitle:                    w.Subtitle,
		Summary:                     w.Summary,
		Cover:                       w.Cover,
		Format:                      w.Format,
		Markdown:                    w.Markdown,
		ASTBlocks:                   toASTBlockDocs(w.ASTBlocks),
		EmbeddedRefs:                toEmbedRefDocs(w.EmbeddedRefs),
		Partition:                   w.Partition,
		SubPartition:                w.SubPartition,
		Tags:                        slices.Clone(w.Tags),
		TagIDs:                      slices.Clone(w.TagIDs),
		CircleID:                    w.CircleID,
		FlairID:                     w.FlairID,
		TemplateValues:              maps.Clone(w.TemplateValues),
		CircleOnly:                  w.CircleOnly,
		Visibility:                  w.Visibility,
		PasswordHash:                w.PasswordHash,
		RequiredTierID:              w.RequiredTierID,
		IsTrialPreview:              w.IsTrialPreview,
		ContainsCommercialPromotion: w.ContainsCommercialPromotion,
		DisclosureLabel:             w.DisclosureLabel,
		AgeRating:                   w.AgeRating,
		CommentPolicy:               toCommentPolicyDoc(w.CommentPolicy),
		ChangeSummary:               w.ChangeSummary,
		CreatedAt:                   w.CreatedAt,
		UpdatedAt:                   w.UpdatedAt,
	}
}

func fromWorkingDraftDoc(d workingDraftDoc) api.WorkingDraft {
	tags := slices.Clone(d.Tags)
	if tags == nil {
		tags = []string{}
	}
	tagIDs := slices.Clone(d.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	refs := fromEmbedRefDocs(d.EmbeddedRefs)
	if refs == nil {
		refs = []api.EmbedRef{}
	}
	vals := maps.Clone(d.TemplateValues)
	if vals == nil {
		vals = map[string]string{}
	}
	cp := fromCommentPolicyDoc(d.CommentPolicy)
	if cp.Mode == "" {
		cp.Mode = api.CommentPolicyOpen
	}
	ar := d.AgeRating
	if ar == "" {
		ar = "all"
	}
	vis := d.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	fmtVal := d.Format
	if fmtVal == "" {
		fmtVal = api.FormatMarkdown
	}
	return api.WorkingDraft{
		ArticleID:                   d.ArticleID,
		AuthorAccountID:             d.AuthorAccountID,
		AuthorUID:                   d.AuthorUID,
		DraftVersion:                d.DraftVersion,
		BaseRevision:                d.BaseRevision,
		Title:                       d.Title,
		Subtitle:                    d.Subtitle,
		Summary:                     d.Summary,
		Cover:                       d.Cover,
		Format:                      fmtVal,
		Markdown:                    d.Markdown,
		ASTBlocks:                   fromASTBlockDocs(d.ASTBlocks),
		EmbeddedRefs:                refs,
		Partition:                   d.Partition,
		SubPartition:                d.SubPartition,
		Tags:                        tags,
		TagIDs:                      tagIDs,
		CircleID:                    d.CircleID,
		FlairID:                     d.FlairID,
		TemplateValues:              vals,
		CircleOnly:                  d.CircleOnly,
		Visibility:                  vis,
		PasswordHash:                d.PasswordHash,
		RequiredTierID:              d.RequiredTierID,
		IsTrialPreview:              d.IsTrialPreview,
		ContainsCommercialPromotion: d.ContainsCommercialPromotion,
		DisclosureLabel:             d.DisclosureLabel,
		AgeRating:                   ar,
		CommentPolicy:               cp,
		ChangeSummary:               d.ChangeSummary,
		CreatedAt:                   d.CreatedAt,
		UpdatedAt:                   d.UpdatedAt,
	}
}

func toRevisionDoc(r api.Revision) revisionDoc {
	return revisionDoc{
		ArticleID:       r.ArticleID,
		RevisionNumber:  r.RevisionNumber,
		Title:           r.Title,
		Subtitle:        r.Subtitle,
		Summary:         r.Summary,
		Format:          r.Format,
		Markdown:        r.Markdown,
		ASTBlocks:       toASTBlockDocs(r.ASTBlocks),
		WordCount:       r.WordCount,
		ChangeSummary:   r.ChangeSummary,
		EditorAccountID: r.EditorAccountID,
		ErrataID:        r.ErrataID,
		CreatedAt:       r.CreatedAt,
	}
}

func fromRevisionDoc(d revisionDoc) api.Revision {
	return api.Revision{
		ArticleID:       d.ArticleID,
		RevisionNumber:  d.RevisionNumber,
		Title:           d.Title,
		Subtitle:        d.Subtitle,
		Summary:         d.Summary,
		Format:          d.Format,
		Markdown:        d.Markdown,
		ASTBlocks:       fromASTBlockDocs(d.ASTBlocks),
		WordCount:       d.WordCount,
		ChangeSummary:   d.ChangeSummary,
		EditorAccountID: d.EditorAccountID,
		ErrataID:        d.ErrataID,
		CreatedAt:       d.CreatedAt,
	}
}

func toErrataDoc(e api.Errata) errataDoc {
	return errataDoc{
		ErrataID:          e.ErrataID,
		ArticleID:         e.ArticleID,
		RevisionNumber:    e.RevisionNumber,
		ProposerAccountID: e.ProposerAccountID,
		ProposerUID:       e.ProposerUID,
		BlockID:           e.BlockID,
		ParagraphHash:     e.ParagraphHash,
		OriginalExcerpt:   e.OriginalExcerpt,
		SuggestedExcerpt:  e.SuggestedExcerpt,
		Reason:            e.Reason,
		Status:            e.Status,
		ReviewNote:        e.ReviewNote,
		ReviewedBy:        e.ReviewedBy,
		CreatedAt:         e.CreatedAt,
		ReviewedAt:        e.ReviewedAt,
	}
}

func fromErrataDoc(d errataDoc) api.Errata {
	return api.Errata{
		ErrataID:          d.ErrataID,
		ArticleID:         d.ArticleID,
		RevisionNumber:    d.RevisionNumber,
		ProposerAccountID: d.ProposerAccountID,
		ProposerUID:       d.ProposerUID,
		BlockID:           d.BlockID,
		ParagraphHash:     d.ParagraphHash,
		OriginalExcerpt:   d.OriginalExcerpt,
		SuggestedExcerpt:  d.SuggestedExcerpt,
		Reason:            d.Reason,
		Status:            d.Status,
		ReviewNote:        d.ReviewNote,
		ReviewedBy:        d.ReviewedBy,
		CreatedAt:         d.CreatedAt,
		ReviewedAt:        d.ReviewedAt,
	}
}

func toCollaboratorDoc(c api.Collaborator) collaboratorDoc {
	return collaboratorDoc{
		ArticleID:   c.ArticleID,
		AccountID:   c.AccountID,
		UID:         c.UID,
		RoleLabel:   c.RoleLabel,
		SortOrder:   c.SortOrder,
		Status:      c.Status,
		InvitedBy:   c.InvitedBy,
		CreatedAt:   c.CreatedAt,
		RespondedAt: c.RespondedAt,
	}
}

func fromCollaboratorDoc(d collaboratorDoc) api.Collaborator {
	return api.Collaborator{
		ArticleID:   d.ArticleID,
		AccountID:   d.AccountID,
		UID:         d.UID,
		RoleLabel:   d.RoleLabel,
		SortOrder:   d.SortOrder,
		Status:      d.Status,
		InvitedBy:   d.InvitedBy,
		CreatedAt:   d.CreatedAt,
		RespondedAt: d.RespondedAt,
	}
}

func toAttachmentDoc(a api.Attachment) attachmentDoc {
	return attachmentDoc{
		AttachmentID:      a.AttachmentID,
		ArticleID:         a.ArticleID,
		UploaderAccountID: a.UploaderAccountID,
		AssetKey:          a.AssetKey,
		Filename:          a.Filename,
		MIMEType:          a.MIMEType,
		SizeBytes:         a.SizeBytes,
		SHA256:            a.SHA256,
		Description:       a.Description,
		SortOrder:         a.SortOrder,
		DownloadCount:     a.DownloadCount,
		CreatedAt:         a.CreatedAt,
	}
}

func fromAttachmentDoc(d attachmentDoc) api.Attachment {
	return api.Attachment{
		AttachmentID:      d.AttachmentID,
		ArticleID:         d.ArticleID,
		UploaderAccountID: d.UploaderAccountID,
		AssetKey:          d.AssetKey,
		Filename:          d.Filename,
		MIMEType:          d.MIMEType,
		SizeBytes:         d.SizeBytes,
		SHA256:            d.SHA256,
		Description:       d.Description,
		SortOrder:         d.SortOrder,
		DownloadCount:     d.DownloadCount,
		CreatedAt:         d.CreatedAt,
	}
}

func toAnthologyItemDocs(in []api.AnthologyItem) []anthologyItemDoc {
	if in == nil {
		return nil
	}
	out := make([]anthologyItemDoc, len(in))
	for i, it := range in {
		out[i] = anthologyItemDoc{
			ArticleID:    it.ArticleID,
			Order:        it.Order,
			ChapterTitle: it.ChapterTitle,
		}
	}
	return out
}

func fromAnthologyItemDocs(in []anthologyItemDoc) []api.AnthologyItem {
	if in == nil {
		return nil
	}
	out := make([]api.AnthologyItem, len(in))
	for i, it := range in {
		out[i] = api.AnthologyItem{
			ArticleID:    it.ArticleID,
			Order:        it.Order,
			ChapterTitle: it.ChapterTitle,
		}
	}
	return out
}

func toAnthologyDoc(a api.Anthology) anthologyDoc {
	return anthologyDoc{
		AnthologyID:     a.AnthologyID,
		OwnerAccountID:  a.OwnerAccountID,
		OwnerUID:        a.OwnerUID,
		Title:           a.Title,
		Description:     a.Description,
		Cover:           a.Cover,
		Completed:       a.Completed,
		Items:           toAnthologyItemDocs(a.Items),
		SubscriberCount: a.SubscriberCount,
		CreatedAt:       a.CreatedAt,
		UpdatedAt:       a.UpdatedAt,
	}
}

func fromAnthologyDoc(d anthologyDoc) api.Anthology {
	return api.Anthology{
		AnthologyID:     d.AnthologyID,
		OwnerAccountID:  d.OwnerAccountID,
		OwnerUID:        d.OwnerUID,
		Title:           d.Title,
		Description:     d.Description,
		Cover:           d.Cover,
		Completed:       d.Completed,
		Items:           fromAnthologyItemDocs(d.Items),
		SubscriberCount: d.SubscriberCount,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func fromAnthologySubscriptionDoc(d anthologySubscriptionDoc) api.AnthologySubscription {
	return api.AnthologySubscription{
		AnthologyID:  d.AnthologyID,
		AccountID:    d.AccountID,
		SubscribedAt: d.SubscribedAt,
	}
}

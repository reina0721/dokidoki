package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

type astBlockDoc struct {
	ID        string   `store:"id"`
	Type      string   `store:"type"`
	Level     int      `store:"level,omitempty"`
	Text      string   `store:"text,omitempty"`
	Language  string   `store:"language,omitempty"`
	Items     []string `store:"items,omitempty"`
	ImageKey  string   `store:"imageKey,omitempty"`
	EmbedKind string   `store:"embedKind,omitempty"`
	EmbedID   string   `store:"embedId,omitempty"`
}

type tocEntryDoc struct {
	ID    string `store:"id"`
	Level int    `store:"level"`
	Text  string `store:"text"`
}

type paragraphAnchorDoc struct {
	Index   int    `store:"index"`
	Hash    string `store:"hash"`
	Preview string `store:"preview"`
}

type embedRefDoc struct {
	Kind string `store:"kind"`
	ID   string `store:"id"`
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
	AuthorAccountID             string               `store:"authorAccountId"`
	AuthorUID                   int64                `store:"authorUid"`
	Title                       string               `store:"title"`
	Summary                     string               `store:"summary"`
	Cover                       string               `store:"cover,omitempty"`
	Format                      string               `store:"format"`
	Markdown                    string               `store:"markdown"`
	ASTBlocks                   []astBlockDoc        `store:"astBlocks,omitempty"`
	SanitizedHTML               string               `store:"sanitizedHtml"`
	WordCount                   int                  `store:"wordCount"`
	ReadingTimeSeconds          int                  `store:"readingTimeSeconds"`
	TOC                         []tocEntryDoc        `store:"toc"`
	Paragraphs                  []paragraphAnchorDoc `store:"paragraphs"`
	EmbeddedRefs                []embedRefDoc        `store:"embeddedRefs"`
	ImageKeys                   []string             `store:"imageKeys,omitempty"`
	Tags                        []string             `store:"tags"`
	TagIDs                      []int64              `store:"tagIds,omitempty"`
	Visibility                  string               `store:"visibility"`
	RequiredTierID              string               `store:"requiredTierId,omitempty"`
	IsTrialPreview              bool                 `store:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool                 `store:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string               `store:"disclosureLabel,omitempty"`
	Status                      string               `store:"status"`
	RejectReason                string               `store:"rejectReason,omitempty"`
	AgeRating                   string               `store:"ageRating"`
	YouthPoolApproved           bool                 `store:"youthPoolApproved"`
	CommentPolicy               commentPolicyDoc     `store:"commentPolicy"`
	IPRegion                    *ipRegionDoc         `store:"ipRegion,omitempty"`
	CurrentRevision             int                  `store:"currentRevision"`
	ViewCount                   int64                `store:"viewCount"`
	PublishedAt                 int64                `store:"publishedAt,omitempty"`
	CreatedAt                   int64                `store:"createdAt"`
	UpdatedAt                   int64                `store:"updatedAt"`
}

type removedArticleDoc struct {
	Article   articleDoc `store:",inline"`
	DeletedAt int64      `store:"deletedAt"`
	DeletedBy string     `store:"deletedBy"`
}

type revisionDoc struct {
	ArticleID       string        `store:"articleId"`
	RevisionNumber  int           `store:"revisionNumber"`
	Title           string        `store:"title"`
	Summary         string        `store:"summary"`
	Format          string        `store:"format"`
	Markdown        string        `store:"markdown"`
	ASTBlocks       []astBlockDoc `store:"astBlocks,omitempty"`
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

func toASTBlockDocs(in []api.ASTBlock) []astBlockDoc {
	if in == nil {
		return nil
	}
	out := make([]astBlockDoc, len(in))
	for i, b := range in {
		out[i] = astBlockDoc{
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

func fromASTBlockDocs(in []astBlockDoc) []api.ASTBlock {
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

func toTOCEntryDocs(in []api.TOCEntry) []tocEntryDoc {
	if in == nil {
		return nil
	}
	out := make([]tocEntryDoc, len(in))
	for i, e := range in {
		out[i] = tocEntryDoc{
			ID:    e.ID,
			Level: e.Level,
			Text:  e.Text,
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
			ID:    e.ID,
			Level: e.Level,
			Text:  e.Text,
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
			Kind: r.Kind,
			ID:   r.ID,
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
			Kind: r.Kind,
			ID:   r.ID,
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
	var publishedAt int64
	if a.Status == api.StatusPublished {
		publishedAt = a.CreatedAt
	}
	return articleDoc{
		ArticleID:                   a.ArticleID,
		AuthorAccountID:             a.AuthorAccountID,
		AuthorUID:                   a.AuthorUID,
		Title:                       a.Title,
		Summary:                     a.Summary,
		Cover:                       a.Cover,
		Format:                      a.Format,
		Markdown:                    a.Markdown,
		ASTBlocks:                   toASTBlockDocs(a.ASTBlocks),
		SanitizedHTML:               a.SanitizedHTML,
		WordCount:                   a.WordCount,
		ReadingTimeSeconds:          a.ReadingTimeSeconds,
		TOC:                         toTOCEntryDocs(a.TOC),
		Paragraphs:                  toParagraphAnchorDocs(a.Paragraphs),
		EmbeddedRefs:                toEmbedRefDocs(a.EmbeddedRefs),
		ImageKeys:                   slices.Clone(a.ImageKeys),
		Tags:                        slices.Clone(a.Tags),
		TagIDs:                      slices.Clone(a.TagIDs),
		Visibility:                  a.Visibility,
		RequiredTierID:              a.RequiredTierID,
		IsTrialPreview:              a.IsTrialPreview,
		ContainsCommercialPromotion: a.ContainsCommercialPromotion,
		DisclosureLabel:             a.DisclosureLabel,
		Status:                      a.Status,
		RejectReason:                a.RejectReason,
		AgeRating:                   a.AgeRating,
		YouthPoolApproved:           a.YouthPoolApproved,
		CommentPolicy:               toCommentPolicyDoc(a.CommentPolicy),
		IPRegion:                    toIPRegionDoc(a.IPRegion),
		CurrentRevision:             a.CurrentRevision,
		ViewCount:                   a.ViewCount,
		PublishedAt:                 publishedAt,
		CreatedAt:                   a.CreatedAt,
		UpdatedAt:                   a.UpdatedAt,
	}
}

func fromArticleDoc(d articleDoc) api.Article {
	return api.Article{
		ArticleID:                   d.ArticleID,
		AuthorAccountID:             d.AuthorAccountID,
		AuthorUID:                   d.AuthorUID,
		Title:                       d.Title,
		Summary:                     d.Summary,
		Cover:                       d.Cover,
		Format:                      d.Format,
		Markdown:                    d.Markdown,
		ASTBlocks:                   fromASTBlockDocs(d.ASTBlocks),
		SanitizedHTML:               d.SanitizedHTML,
		WordCount:                   d.WordCount,
		ReadingTimeSeconds:          d.ReadingTimeSeconds,
		TOC:                         fromTOCEntryDocs(d.TOC),
		Paragraphs:                  fromParagraphAnchorDocs(d.Paragraphs),
		EmbeddedRefs:                fromEmbedRefDocs(d.EmbeddedRefs),
		ImageKeys:                   slices.Clone(d.ImageKeys),
		Tags:                        slices.Clone(d.Tags),
		TagIDs:                      slices.Clone(d.TagIDs),
		Visibility:                  d.Visibility,
		RequiredTierID:              d.RequiredTierID,
		IsTrialPreview:              d.IsTrialPreview,
		ContainsCommercialPromotion: d.ContainsCommercialPromotion,
		DisclosureLabel:             d.DisclosureLabel,
		Status:                      d.Status,
		RejectReason:                d.RejectReason,
		AgeRating:                   d.AgeRating,
		YouthPoolApproved:           d.YouthPoolApproved,
		CommentPolicy:               fromCommentPolicyDoc(d.CommentPolicy),
		IPRegion:                    fromIPRegionDoc(d.IPRegion),
		CurrentRevision:             d.CurrentRevision,
		ViewCount:                   d.ViewCount,
		CreatedAt:                   d.CreatedAt,
		UpdatedAt:                   d.UpdatedAt,
	}
}

func toRevisionDoc(r api.Revision) revisionDoc {
	return revisionDoc{
		ArticleID:       r.ArticleID,
		RevisionNumber:  r.RevisionNumber,
		Title:           r.Title,
		Summary:         r.Summary,
		Format:          r.Format,
		Markdown:        r.Markdown,
		ASTBlocks:       toASTBlockDocs(r.ASTBlocks),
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
		Summary:         d.Summary,
		Format:          d.Format,
		Markdown:        d.Markdown,
		ASTBlocks:       fromASTBlockDocs(d.ASTBlocks),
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

package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

type astBlockDoc struct {
	ID        string   `bson:"id"`
	Type      string   `bson:"type"`
	Level     int      `bson:"level,omitempty"`
	Text      string   `bson:"text,omitempty"`
	Language  string   `bson:"language,omitempty"`
	Items     []string `bson:"items,omitempty"`
	ImageKey  string   `bson:"imageKey,omitempty"`
	EmbedKind string   `bson:"embedKind,omitempty"`
	EmbedID   string   `bson:"embedId,omitempty"`
}

type tocEntryDoc struct {
	ID    string `bson:"id"`
	Level int    `bson:"level"`
	Text  string `bson:"text"`
}

type paragraphAnchorDoc struct {
	Index   int    `bson:"index"`
	Hash    string `bson:"hash"`
	Preview string `bson:"preview"`
}

type embedRefDoc struct {
	Kind string `bson:"kind"`
	ID   string `bson:"id"`
}

type commentPolicyDoc struct {
	Mode          string `bson:"mode"`
	MinFollowDays int    `bson:"minFollowDays,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `bson:"countryCode,omitempty"`
	RegionName  string `bson:"regionName,omitempty"`
}

type articleDoc struct {
	ArticleID          string               `bson:"articleId"`
	AuthorAccountID    string               `bson:"authorAccountId"`
	AuthorUID          int64                `bson:"authorUid"`
	Title              string               `bson:"title"`
	Summary            string               `bson:"summary"`
	Cover              string               `bson:"cover,omitempty"`
	Format             string               `bson:"format"`
	Markdown           string               `bson:"markdown"`
	ASTBlocks          []astBlockDoc        `bson:"astBlocks,omitempty"`
	SanitizedHTML      string               `bson:"sanitizedHtml"`
	WordCount          int                  `bson:"wordCount"`
	ReadingTimeSeconds int                  `bson:"readingTimeSeconds"`
	TOC                []tocEntryDoc        `bson:"toc"`
	Paragraphs         []paragraphAnchorDoc `bson:"paragraphs"`
	EmbeddedRefs       []embedRefDoc        `bson:"embeddedRefs"`
	ImageKeys          []string             `bson:"imageKeys,omitempty"`
	Tags               []string             `bson:"tags"`
	Visibility         string               `bson:"visibility"`
	Status             string               `bson:"status"`
	RejectReason       string               `bson:"rejectReason,omitempty"`
	AgeRating          string               `bson:"ageRating"`
	YouthPoolApproved  bool                 `bson:"youthPoolApproved"`
	CommentPolicy      commentPolicyDoc     `bson:"commentPolicy"`
	IPRegion           *ipRegionDoc         `bson:"ipRegion,omitempty"`
	CurrentRevision    int                  `bson:"currentRevision"`
	ViewCount          int64                `bson:"viewCount"`
	CreatedAt          int64                `bson:"createdAt"`
	UpdatedAt          int64                `bson:"updatedAt"`
}

type removedArticleDoc struct {
	Article   articleDoc `bson:",inline"`
	DeletedAt int64      `bson:"deletedAt"`
	DeletedBy string     `bson:"deletedBy"`
}

type revisionDoc struct {
	ArticleID       string        `bson:"articleId"`
	RevisionNumber  int           `bson:"revisionNumber"`
	Title           string        `bson:"title"`
	Summary         string        `bson:"summary"`
	Format          string        `bson:"format"`
	Markdown        string        `bson:"markdown"`
	ASTBlocks       []astBlockDoc `bson:"astBlocks,omitempty"`
	ChangeSummary   string        `bson:"changeSummary,omitempty"`
	EditorAccountID string        `bson:"editorAccountId"`
	ErrataID        string        `bson:"errataId,omitempty"`
	CreatedAt       int64         `bson:"createdAt"`
}

type errataDoc struct {
	ErrataID          string `bson:"errataId"`
	ArticleID         string `bson:"articleId"`
	RevisionNumber    int    `bson:"revisionNumber"`
	ProposerAccountID string `bson:"proposerAccountId"`
	ProposerUID       int64  `bson:"proposerUid"`
	ParagraphHash     string `bson:"paragraphHash,omitempty"`
	OriginalExcerpt   string `bson:"originalExcerpt"`
	SuggestedExcerpt  string `bson:"suggestedExcerpt"`
	Reason            string `bson:"reason"`
	Status            string `bson:"status"`
	ReviewNote        string `bson:"reviewNote,omitempty"`
	ReviewedBy        string `bson:"reviewedBy,omitempty"`
	CreatedAt         int64  `bson:"createdAt"`
	ReviewedAt        int64  `bson:"reviewedAt,omitempty"`
}

type anthologyItemDoc struct {
	ArticleID    string `bson:"articleId"`
	Order        int    `bson:"order"`
	ChapterTitle string `bson:"chapterTitle,omitempty"`
}

type anthologyDoc struct {
	AnthologyID     string             `bson:"anthologyId"`
	OwnerAccountID  string             `bson:"ownerAccountId"`
	OwnerUID        int64              `bson:"ownerUid"`
	Title           string             `bson:"title"`
	Description     string             `bson:"description"`
	Cover           string             `bson:"cover,omitempty"`
	Completed       bool               `bson:"completed"`
	Items           []anthologyItemDoc `bson:"items"`
	SubscriberCount int64              `bson:"subscriberCount"`
	CreatedAt       int64              `bson:"createdAt"`
	UpdatedAt       int64              `bson:"updatedAt"`
}

type anthologySubscriptionDoc struct {
	AnthologyID  string `bson:"anthologyId"`
	AccountID    string `bson:"accountId"`
	SubscribedAt int64  `bson:"subscribedAt"`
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
	return articleDoc{
		ArticleID:          a.ArticleID,
		AuthorAccountID:    a.AuthorAccountID,
		AuthorUID:          a.AuthorUID,
		Title:              a.Title,
		Summary:            a.Summary,
		Cover:              a.Cover,
		Format:             a.Format,
		Markdown:           a.Markdown,
		ASTBlocks:          toASTBlockDocs(a.ASTBlocks),
		SanitizedHTML:      a.SanitizedHTML,
		WordCount:          a.WordCount,
		ReadingTimeSeconds: a.ReadingTimeSeconds,
		TOC:                toTOCEntryDocs(a.TOC),
		Paragraphs:         toParagraphAnchorDocs(a.Paragraphs),
		EmbeddedRefs:       toEmbedRefDocs(a.EmbeddedRefs),
		ImageKeys:          slices.Clone(a.ImageKeys),
		Tags:               slices.Clone(a.Tags),
		Visibility:         a.Visibility,
		Status:             a.Status,
		RejectReason:       a.RejectReason,
		AgeRating:          a.AgeRating,
		YouthPoolApproved:  a.YouthPoolApproved,
		CommentPolicy:      toCommentPolicyDoc(a.CommentPolicy),
		IPRegion:           toIPRegionDoc(a.IPRegion),
		CurrentRevision:    a.CurrentRevision,
		ViewCount:          a.ViewCount,
		CreatedAt:          a.CreatedAt,
		UpdatedAt:          a.UpdatedAt,
	}
}

func fromArticleDoc(d articleDoc) api.Article {
	return api.Article{
		ArticleID:          d.ArticleID,
		AuthorAccountID:    d.AuthorAccountID,
		AuthorUID:          d.AuthorUID,
		Title:              d.Title,
		Summary:            d.Summary,
		Cover:              d.Cover,
		Format:             d.Format,
		Markdown:           d.Markdown,
		ASTBlocks:          fromASTBlockDocs(d.ASTBlocks),
		SanitizedHTML:      d.SanitizedHTML,
		WordCount:          d.WordCount,
		ReadingTimeSeconds: d.ReadingTimeSeconds,
		TOC:                fromTOCEntryDocs(d.TOC),
		Paragraphs:         fromParagraphAnchorDocs(d.Paragraphs),
		EmbeddedRefs:       fromEmbedRefDocs(d.EmbeddedRefs),
		ImageKeys:          slices.Clone(d.ImageKeys),
		Tags:               slices.Clone(d.Tags),
		Visibility:         d.Visibility,
		Status:             d.Status,
		RejectReason:       d.RejectReason,
		AgeRating:          d.AgeRating,
		YouthPoolApproved:  d.YouthPoolApproved,
		CommentPolicy:      fromCommentPolicyDoc(d.CommentPolicy),
		IPRegion:           fromIPRegionDoc(d.IPRegion),
		CurrentRevision:    d.CurrentRevision,
		ViewCount:          d.ViewCount,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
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

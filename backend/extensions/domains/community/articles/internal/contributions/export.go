package contributions

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

type exportASTBlock struct {
	ID             string   `json:"id"`
	Type           string   `json:"type"`
	Level          int      `json:"level,omitempty"`
	Text           string   `json:"text,omitempty"`
	Title          string   `json:"title,omitempty"`
	Language       string   `json:"language,omitempty"`
	Filename       string   `json:"filename,omitempty"`
	HighlightLines string   `json:"highlightLines,omitempty"`
	ListKind       string   `json:"listKind,omitempty"`
	Items          []string `json:"items,omitempty"`
	CalloutKind    string   `json:"calloutKind,omitempty"`
	ImageKey       string   `json:"imageKey,omitempty"`
	EmbedKind      string   `json:"embedKind,omitempty"`
	EmbedID        string   `json:"embedId,omitempty"`
	StartSeconds   int      `json:"startSeconds,omitempty"`
	AttachmentID   string   `json:"attachmentId,omitempty"`
	FootnoteID     string   `json:"footnoteId,omitempty"`
}

type exportTOCEntry struct {
	ID      string `json:"id"`
	BlockID string `json:"blockId,omitempty"`
	Level   int    `json:"level"`
	Text    string `json:"text"`
}

type exportParagraphAnchor struct {
	Index   int    `json:"index"`
	BlockID string `json:"blockId,omitempty"`
	Hash    string `json:"hash"`
	Preview string `json:"preview"`
}

type exportEmbedRef struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	StartSeconds int    `json:"startSeconds,omitempty"`
}

type exportCommentPolicy struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays,omitempty"`
}

type exportIPRegion struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
}

type exportArticle struct {
	ArticleID                   string                  `json:"articleId"`
	ArticleNo                   int64                   `json:"articleNo,omitempty"`
	ShortCode                   string                  `json:"shortCode,omitempty"`
	AuthorAccountID             string                  `json:"authorAccountId"`
	AuthorUID                   int64                   `json:"authorUid"`
	CollaboratorUIDs            []int64                 `json:"collaboratorUids,omitempty"`
	Title                       string                  `json:"title"`
	Subtitle                    string                  `json:"subtitle,omitempty"`
	Summary                     string                  `json:"summary"`
	Cover                       string                  `json:"cover,omitempty"`
	Format                      string                  `json:"format"`
	Markdown                    string                  `json:"markdown"`
	ASTBlocks                   []exportASTBlock        `json:"astBlocks,omitempty"`
	SanitizedHTML               string                  `json:"sanitizedHtml"`
	WordCount                   int                     `json:"wordCount"`
	ReadingTimeSeconds          int                     `json:"readingTimeSeconds"`
	TOC                         []exportTOCEntry        `json:"toc"`
	Paragraphs                  []exportParagraphAnchor `json:"paragraphs"`
	EmbeddedRefs                []exportEmbedRef        `json:"embeddedRefs"`
	ImageKeys                   []string                `json:"imageKeys,omitempty"`
	Partition                   string                  `json:"partition,omitempty"`
	SubPartition                string                  `json:"subPartition,omitempty"`
	Tags                        []string                `json:"tags"`
	TagIDs                      []int64                 `json:"tagIds,omitempty"`
	CircleID                    string                  `json:"circleId,omitempty"`
	FlairID                     string                  `json:"flairId,omitempty"`
	TemplateValues              map[string]string       `json:"templateValues,omitempty"`
	CircleOnly                  bool                    `json:"circleOnly,omitempty"`
	Visibility                  string                  `json:"visibility"`
	RequiredTierID              string                  `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool                    `json:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool                    `json:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string                  `json:"disclosureLabel,omitempty"`
	Status                      string                  `json:"status"`
	RejectReason                string                  `json:"rejectReason,omitempty"`
	AgeRating                   string                  `json:"ageRating"`
	YouthPoolApproved           bool                    `json:"youthPoolApproved"`
	CommentPolicy               exportCommentPolicy     `json:"commentPolicy"`
	IPRegion                    *exportIPRegion         `json:"ipRegion,omitempty"`
	CurrentRevision             int                     `json:"currentRevision"`
	ViewCount                   int64                   `json:"viewCount"`
	ReplyCount                  int64                   `json:"replyCount"`
	AnnotationCount             int64                   `json:"annotationCount"`
	CreatedAt                   int64                   `json:"createdAt"`
	UpdatedAt                   int64                   `json:"updatedAt"`
}

type exportWorkingDraft struct {
	ArticleID    string `json:"articleId"`
	DraftVersion int64  `json:"draftVersion"`
	BaseRevision int    `json:"baseRevision"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle,omitempty"`
	Summary      string `json:"summary"`
	Format       string `json:"format"`
	Markdown     string `json:"markdown"`
	CircleID     string `json:"circleId,omitempty"`
	Visibility   string `json:"visibility"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type exportCollaborator struct {
	ArticleID   string `json:"articleId"`
	UID         int64  `json:"uid"`
	RoleLabel   string `json:"roleLabel"`
	Status      string `json:"status"`
	CreatedAt   int64  `json:"createdAt"`
	RespondedAt int64  `json:"respondedAt,omitempty"`
}

type exportAttachment struct {
	AttachmentID  string `json:"attachmentId"`
	ArticleID     string `json:"articleId"`
	Filename      string `json:"filename"`
	MIMEType      string `json:"mimeType"`
	SizeBytes     int64  `json:"sizeBytes"`
	SHA256        string `json:"sha256"`
	DownloadCount int64  `json:"downloadCount"`
	CreatedAt     int64  `json:"createdAt"`
}

type exportAnthologyItem struct {
	ArticleID    string `json:"articleId"`
	Order        int    `json:"order"`
	ChapterTitle string `json:"chapterTitle,omitempty"`
}

type exportAnthology struct {
	AnthologyID     string                `json:"anthologyId"`
	OwnerAccountID  string                `json:"ownerAccountId"`
	OwnerUID        int64                 `json:"ownerUid"`
	Title           string                `json:"title"`
	Description     string                `json:"description"`
	Cover           string                `json:"cover,omitempty"`
	Completed       bool                  `json:"completed"`
	Items           []exportAnthologyItem `json:"items"`
	SubscriberCount int64                 `json:"subscriberCount"`
	CreatedAt       int64                 `json:"createdAt"`
	UpdatedAt       int64                 `json:"updatedAt"`
}

type exportAnthologySubscription struct {
	AnthologyID  string `json:"anthologyId"`
	AccountID    string `json:"accountId"`
	SubscribedAt int64  `json:"subscribedAt"`
}

type exportErrata struct {
	ErrataID          string `json:"errataId"`
	ArticleID         string `json:"articleId"`
	RevisionNumber    int    `json:"revisionNumber"`
	ProposerAccountID string `json:"proposerAccountId"`
	ProposerUID       int64  `json:"proposerUid"`
	BlockID           string `json:"blockId,omitempty"`
	ParagraphHash     string `json:"paragraphHash,omitempty"`
	OriginalExcerpt   string `json:"originalExcerpt"`
	SuggestedExcerpt  string `json:"suggestedExcerpt"`
	Reason            string `json:"reason"`
	Status            string `json:"status"`
	ReviewNote        string `json:"reviewNote,omitempty"`
	ReviewedBy        string `json:"reviewedBy,omitempty"`
	CreatedAt         int64  `json:"createdAt"`
	ReviewedAt        int64  `json:"reviewedAt,omitempty"`
}

type exportBundle struct {
	Articles               []exportArticle               `json:"articles"`
	WorkingDrafts          []exportWorkingDraft          `json:"workingDrafts"`
	Collaborations         []exportCollaborator          `json:"collaborations"`
	Attachments            []exportAttachment            `json:"attachments"`
	Anthologies            []exportAnthology             `json:"anthologies"`
	AnthologySubscriptions []exportAnthologySubscription `json:"anthologySubscriptions"`
	Errata                 []exportErrata                `json:"errata"`
}

func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	articles := make([]exportArticle, len(bundle.Articles))
	for i, a := range bundle.Articles {
		var astBlocks []exportASTBlock
		if len(a.ASTBlocks) > 0 {
			astBlocks = make([]exportASTBlock, len(a.ASTBlocks))
			for j, b := range a.ASTBlocks {
				astBlocks[j] = exportASTBlock{
					ID:             b.ID,
					Type:           b.Type,
					Level:          b.Level,
					Text:           b.Text,
					Title:          b.Title,
					Language:       b.Language,
					Filename:       b.Filename,
					HighlightLines: b.HighlightLines,
					ListKind:       b.ListKind,
					Items:          slices.Clone(b.Items),
					CalloutKind:    b.CalloutKind,
					ImageKey:       b.ImageKey,
					EmbedKind:      b.EmbedKind,
					EmbedID:        b.EmbedID,
					StartSeconds:   b.StartSeconds,
					AttachmentID:   b.AttachmentID,
					FootnoteID:     b.FootnoteID,
				}
			}
		}
		toc := make([]exportTOCEntry, len(a.TOC))
		for j, e := range a.TOC {
			toc[j] = exportTOCEntry{ID: e.ID, BlockID: e.BlockID, Level: e.Level, Text: e.Text}
		}
		paragraphs := make([]exportParagraphAnchor, len(a.Paragraphs))
		for j, p := range a.Paragraphs {
			paragraphs[j] = exportParagraphAnchor{Index: p.Index, BlockID: p.BlockID, Hash: p.Hash, Preview: p.Preview}
		}
		refs := make([]exportEmbedRef, len(a.EmbeddedRefs))
		for j, r := range a.EmbeddedRefs {
			refs[j] = exportEmbedRef{Kind: r.Kind, ID: r.ID, StartSeconds: r.StartSeconds}
		}
		tags := slices.Clone(a.Tags)
		if tags == nil {
			tags = []string{}
		}
		var ipRegion *exportIPRegion
		if a.IPRegion != nil {
			ipRegion = &exportIPRegion{
				CountryCode: a.IPRegion.CountryCode,
				RegionName:  a.IPRegion.RegionName,
			}
		}
		articles[i] = exportArticle{
			ArticleID:                   a.ArticleID,
			ArticleNo:                   a.ArticleNo,
			ShortCode:                   a.ShortCode,
			AuthorAccountID:             a.AuthorAccountID,
			AuthorUID:                   a.AuthorUID,
			CollaboratorUIDs:            slices.Clone(a.CollaboratorUIDs),
			Title:                       a.Title,
			Subtitle:                    a.Subtitle,
			Summary:                     a.Summary,
			Cover:                       a.Cover,
			Format:                      a.Format,
			Markdown:                    a.Markdown,
			ASTBlocks:                   astBlocks,
			SanitizedHTML:               a.SanitizedHTML,
			WordCount:                   a.WordCount,
			ReadingTimeSeconds:          a.ReadingTimeSeconds,
			TOC:                         toc,
			Paragraphs:                  paragraphs,
			EmbeddedRefs:                refs,
			ImageKeys:                   slices.Clone(a.ImageKeys),
			Partition:                   a.Partition,
			SubPartition:                a.SubPartition,
			Tags:                        tags,
			TagIDs:                      slices.Clone(a.TagIDs),
			CircleID:                    a.CircleID,
			FlairID:                     a.FlairID,
			TemplateValues:              maps.Clone(a.TemplateValues),
			CircleOnly:                  a.CircleOnly,
			Visibility:                  a.Visibility,
			RequiredTierID:              a.RequiredTierID,
			IsTrialPreview:              a.IsTrialPreview,
			ContainsCommercialPromotion: a.ContainsCommercialPromotion,
			DisclosureLabel:             a.DisclosureLabel,
			Status:                      a.Status,
			RejectReason:                a.RejectReason,
			AgeRating:                   a.AgeRating,
			YouthPoolApproved:           a.YouthPoolApproved,
			CommentPolicy: exportCommentPolicy{
				Mode:          a.CommentPolicy.Mode,
				MinFollowDays: a.CommentPolicy.MinFollowDays,
			},
			IPRegion:        ipRegion,
			CurrentRevision: a.CurrentRevision,
			ViewCount:       a.ViewCount,
			ReplyCount:      a.ReplyCount,
			AnnotationCount: a.AnnotationCount,
			CreatedAt:       a.CreatedAt,
			UpdatedAt:       a.UpdatedAt,
		}
	}

	drafts := make([]exportWorkingDraft, len(bundle.WorkingDrafts))
	for i, d := range bundle.WorkingDrafts {
		drafts[i] = exportWorkingDraft{
			ArticleID:    d.ArticleID,
			DraftVersion: d.DraftVersion,
			BaseRevision: d.BaseRevision,
			Title:        d.Title,
			Subtitle:     d.Subtitle,
			Summary:      d.Summary,
			Format:       d.Format,
			Markdown:     d.Markdown,
			CircleID:     d.CircleID,
			Visibility:   d.Visibility,
			CreatedAt:    d.CreatedAt,
			UpdatedAt:    d.UpdatedAt,
		}
	}

	collabs := make([]exportCollaborator, len(bundle.Collaborations))
	for i, c := range bundle.Collaborations {
		collabs[i] = exportCollaborator{
			ArticleID:   c.ArticleID,
			UID:         c.UID,
			RoleLabel:   c.RoleLabel,
			Status:      c.Status,
			CreatedAt:   c.CreatedAt,
			RespondedAt: c.RespondedAt,
		}
	}

	attachments := make([]exportAttachment, len(bundle.Attachments))
	for i, att := range bundle.Attachments {
		attachments[i] = exportAttachment{
			AttachmentID:  att.AttachmentID,
			ArticleID:     att.ArticleID,
			Filename:      att.Filename,
			MIMEType:      att.MIMEType,
			SizeBytes:     att.SizeBytes,
			SHA256:        att.SHA256,
			DownloadCount: att.DownloadCount,
			CreatedAt:     att.CreatedAt,
		}
	}

	anthologies := make([]exportAnthology, len(bundle.Anthologies))
	for i, a := range bundle.Anthologies {
		items := make([]exportAnthologyItem, len(a.Items))
		for j, it := range a.Items {
			items[j] = exportAnthologyItem{
				ArticleID:    it.ArticleID,
				Order:        it.Order,
				ChapterTitle: it.ChapterTitle,
			}
		}
		anthologies[i] = exportAnthology{
			AnthologyID:     a.AnthologyID,
			OwnerAccountID:  a.OwnerAccountID,
			OwnerUID:        a.OwnerUID,
			Title:           a.Title,
			Description:     a.Description,
			Cover:           a.Cover,
			Completed:       a.Completed,
			Items:           items,
			SubscriberCount: a.SubscriberCount,
			CreatedAt:       a.CreatedAt,
			UpdatedAt:       a.UpdatedAt,
		}
	}

	subs := make([]exportAnthologySubscription, len(bundle.AnthologySubscriptions))
	for i, s := range bundle.AnthologySubscriptions {
		subs[i] = exportAnthologySubscription{
			AnthologyID:  s.AnthologyID,
			AccountID:    s.AccountID,
			SubscribedAt: s.SubscribedAt,
		}
	}

	errata := make([]exportErrata, len(bundle.Errata))
	for i, e := range bundle.Errata {
		errata[i] = exportErrata{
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

	return json.MarshalIndent(exportBundle{
		Articles:               articles,
		WorkingDrafts:          drafts,
		Collaborations:         collabs,
		Attachments:            attachments,
		Anthologies:            anthologies,
		AnthologySubscriptions: subs,
		Errata:                 errata,
	}, "", "  ")
}

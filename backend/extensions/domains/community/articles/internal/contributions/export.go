package contributions

import (
	"encoding/json"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

type exportASTBlock struct {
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

type exportTOCEntry struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}

type exportParagraphAnchor struct {
	Index   int    `json:"index"`
	Hash    string `json:"hash"`
	Preview string `json:"preview"`
}

type exportEmbedRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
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
	ArticleID          string                  `json:"articleId"`
	AuthorAccountID    string                  `json:"authorAccountId"`
	AuthorUID          int64                   `json:"authorUid"`
	Title              string                  `json:"title"`
	Summary            string                  `json:"summary"`
	Cover              string                  `json:"cover,omitempty"`
	Format             string                  `json:"format"`
	Markdown           string                  `json:"markdown"`
	ASTBlocks          []exportASTBlock        `json:"astBlocks,omitempty"`
	SanitizedHTML      string                  `json:"sanitizedHtml"`
	WordCount          int                     `json:"wordCount"`
	ReadingTimeSeconds int                     `json:"readingTimeSeconds"`
	TOC                []exportTOCEntry        `json:"toc"`
	Paragraphs         []exportParagraphAnchor `json:"paragraphs"`
	EmbeddedRefs       []exportEmbedRef        `json:"embeddedRefs"`
	ImageKeys                   []string                `json:"imageKeys,omitempty"`
	Tags                        []string                `json:"tags"`
	TagIDs                      []int64                 `json:"tagIds,omitempty"`
	Visibility                  string                  `json:"visibility"`
	RequiredTierID              string                  `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool                    `json:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool                    `json:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string                  `json:"disclosureLabel,omitempty"`
	Status                      string                  `json:"status"`
	RejectReason       string                  `json:"rejectReason,omitempty"`
	AgeRating          string                  `json:"ageRating"`
	YouthPoolApproved  bool                    `json:"youthPoolApproved"`
	CommentPolicy      exportCommentPolicy     `json:"commentPolicy"`
	IPRegion           *exportIPRegion         `json:"ipRegion,omitempty"`
	CurrentRevision    int                     `json:"currentRevision"`
	ViewCount          int64                   `json:"viewCount"`
	CreatedAt          int64                   `json:"createdAt"`
	UpdatedAt          int64                   `json:"updatedAt"`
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
		}
		toc := make([]exportTOCEntry, len(a.TOC))
		for j, e := range a.TOC {
			toc[j] = exportTOCEntry{ID: e.ID, Level: e.Level, Text: e.Text}
		}
		paragraphs := make([]exportParagraphAnchor, len(a.Paragraphs))
		for j, p := range a.Paragraphs {
			paragraphs[j] = exportParagraphAnchor{Index: p.Index, Hash: p.Hash, Preview: p.Preview}
		}
		refs := make([]exportEmbedRef, len(a.EmbeddedRefs))
		for j, r := range a.EmbeddedRefs {
			refs[j] = exportEmbedRef{Kind: r.Kind, ID: r.ID}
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
			ArticleID:          a.ArticleID,
			AuthorAccountID:    a.AuthorAccountID,
			AuthorUID:          a.AuthorUID,
			Title:              a.Title,
			Summary:            a.Summary,
			Cover:              a.Cover,
			Format:             a.Format,
			Markdown:           a.Markdown,
			ASTBlocks:          astBlocks,
			SanitizedHTML:      a.SanitizedHTML,
			WordCount:          a.WordCount,
			ReadingTimeSeconds: a.ReadingTimeSeconds,
			TOC:                toc,
			Paragraphs:         paragraphs,
			EmbeddedRefs:       refs,
			ImageKeys:                   slices.Clone(a.ImageKeys),
			Tags:                        tags,
			TagIDs:                      slices.Clone(a.TagIDs),
			Visibility:                  a.Visibility,
			RequiredTierID:              a.RequiredTierID,
			IsTrialPreview:              a.IsTrialPreview,
			ContainsCommercialPromotion: a.ContainsCommercialPromotion,
			DisclosureLabel:             a.DisclosureLabel,
			Status:                      a.Status,
			RejectReason:       a.RejectReason,
			AgeRating:          a.AgeRating,
			YouthPoolApproved:  a.YouthPoolApproved,
			CommentPolicy: exportCommentPolicy{
				Mode:          a.CommentPolicy.Mode,
				MinFollowDays: a.CommentPolicy.MinFollowDays,
			},
			IPRegion:        ipRegion,
			CurrentRevision: a.CurrentRevision,
			ViewCount:       a.ViewCount,
			CreatedAt:       a.CreatedAt,
			UpdatedAt:       a.UpdatedAt,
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
		Anthologies:            anthologies,
		AnthologySubscriptions: subs,
		Errata:                 errata,
	}, "", "  ")
}

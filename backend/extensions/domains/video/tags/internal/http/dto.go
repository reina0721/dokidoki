package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

type LocalizedNameDTO struct {
	Locale      string   `json:"locale"`
	PrimaryName string   `json:"primaryName"`
	Aliases     []string `json:"aliases,omitempty"`
}

type CreateTagRequest struct {
	DefaultLocale string             `json:"defaultLocale"`
	Names         []LocalizedNameDTO `json:"names"`
}

type UpdateTagRequest struct {
	DefaultLocale string             `json:"defaultLocale,omitempty"`
	Names         []LocalizedNameDTO `json:"names"`
}

type UpdateTagWikiRequest struct {
	WikiSummary     map[string]string `json:"wikiSummary,omitempty"`
	WikiDescription map[string]string `json:"wikiDescription,omitempty"`
	CoverKey        *string           `json:"coverKey,omitempty"`
	EditComment     string            `json:"editComment,omitempty"`
}

type MergeTagRequest struct {
	TargetTagID int64 `json:"targetTagId"`
}

type LockTagRequest struct {
	Reason string `json:"reason,omitempty"`
}

type FeaturedWorkInputDTO struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Order int    `json:"order"`
}

type SetFeaturedWorksRequest struct {
	Works []FeaturedWorkInputDTO `json:"works"`
}

type TagData struct {
	TagID           int64              `json:"tagId"`
	DefaultLocale   string             `json:"defaultLocale"`
	DisplayName     string             `json:"displayName"`
	DisplayLocale   string             `json:"displayLocale"`
	Names           []LocalizedNameDTO `json:"names"`
	CoverKey        string             `json:"coverKey,omitempty"`
	ParentTagIDs    []int64            `json:"parentTagIds,omitempty"`
	MergedIntoTagID int64              `json:"mergedIntoTagId,omitempty"`
	Locked          bool               `json:"locked,omitempty"`
	UsageCount      int64              `json:"usageCount,omitempty"`
	SubscriberCount int64              `json:"subscriberCount,omitempty"`
	CreatedAt       string             `json:"createdAt,omitempty"`
	UpdatedAt       string             `json:"updatedAt,omitempty"`
}

type TagRelationDTO struct {
	TagID           int64  `json:"tagId"`
	DefaultLocale   string `json:"defaultLocale"`
	DisplayName     string `json:"displayName"`
	DisplayLocale   string `json:"displayLocale"`
	MergedIntoTagID int64  `json:"mergedIntoTagId,omitempty"`
	Locked          bool   `json:"locked,omitempty"`
}

type TagWikiData struct {
	TagID                 int64              `json:"tagId"`
	CanonicalTagID        int64              `json:"canonicalTagId"`
	MergedIntoTagID       int64              `json:"mergedIntoTagId,omitempty"`
	DefaultLocale         string             `json:"defaultLocale"`
	DisplayName           string             `json:"displayName"`
	DisplayLocale         string             `json:"displayLocale"`
	Names                 []LocalizedNameDTO `json:"names"`
	WikiSummary           string             `json:"wikiSummary,omitempty"`
	WikiSummaryLocale     string             `json:"wikiSummaryLocale,omitempty"`
	WikiDescription       string             `json:"wikiDescription,omitempty"`
	WikiDescriptionLocale string             `json:"wikiDescriptionLocale,omitempty"`
	WikiSummaries         map[string]string  `json:"wikiSummaries,omitempty"`
	WikiDescriptions      map[string]string  `json:"wikiDescriptions,omitempty"`
	CoverKey              string             `json:"coverKey,omitempty"`
	Locked                bool               `json:"locked"`
	ManualLocked          bool               `json:"manualLocked"`
	HeatLocked            bool               `json:"heatLocked"`
	LockReason            string             `json:"lockReason,omitempty"`
	LockedAt              string             `json:"lockedAt,omitempty"`
	UsageCount            int64              `json:"usageCount"`
	SubscriberCount       int64              `json:"subscriberCount"`
	Subscribed            bool               `json:"subscribed"`
	FeaturedCount         int                `json:"featuredCount"`
	Parents               []TagRelationDTO   `json:"parents"`
	Children              []TagRelationDTO   `json:"children"`
	Synonyms              []TagRelationDTO   `json:"synonyms"`
	RevisionNumber        int64              `json:"revisionNumber,omitempty"`
	CreatedAt             string             `json:"createdAt,omitempty"`
	UpdatedAt             string             `json:"updatedAt,omitempty"`
}

type TagSubscriptionData struct {
	TagID           int64 `json:"tagId"`
	RequestedTagID  int64 `json:"requestedTagId"`
	Subscribed      bool  `json:"subscribed"`
	SubscriberCount int64 `json:"subscriberCount"`
}

type SubscribedTagItemDTO struct {
	TagID             int64  `json:"tagId"`
	DefaultLocale     string `json:"defaultLocale"`
	DisplayName       string `json:"displayName"`
	DisplayLocale     string `json:"displayLocale"`
	WikiSummary       string `json:"wikiSummary,omitempty"`
	WikiSummaryLocale string `json:"wikiSummaryLocale,omitempty"`
	CoverKey          string `json:"coverKey,omitempty"`
	UsageCount        int64  `json:"usageCount"`
	SubscriberCount   int64  `json:"subscriberCount"`
	SubscribedAt      string `json:"subscribedAt,omitempty"`
}

type MergeTagResultDTO struct {
	SourceTagID         int64 `json:"sourceTagId"`
	CanonicalTagID      int64 `json:"canonicalTagId"`
	RepointedAliasCount int64 `json:"repointedAliasCount"`
	MovedSubscribers    int64 `json:"movedSubscribers"`
}

type FeaturedWorkItemDTO struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Order   int    `json:"order"`
	AddedBy string `json:"addedBy,omitempty"`
	AddedAt string `json:"addedAt,omitempty"`
}

type TagFeaturedListData struct {
	TagID         int64                 `json:"tagId"`
	FeaturedWorks []FeaturedWorkItemDTO `json:"featuredWorks"`
}

type TagWorkDTO struct {
	Kind        string  `json:"kind"`
	ID          string  `json:"id"`
	ShortCode   string  `json:"shortCode,omitempty"`
	Title       string  `json:"title"`
	Summary     string  `json:"summary,omitempty"`
	CoverURL    string  `json:"coverUrl,omitempty"`
	AuthorUID   int64   `json:"authorUid,omitempty"`
	TagIDs      []int64 `json:"tagIds,omitempty"`
	Popularity  int64   `json:"popularity"`
	PublishedAt string  `json:"publishedAt,omitempty"`
	Featured    bool    `json:"featured,omitempty"`
	Order       int     `json:"order,omitempty"`
}

type TagWikiRevisionDTO struct {
	TagID           int64             `json:"tagId"`
	RevisionNumber  int64             `json:"revisionNumber"`
	EditorAccountID string            `json:"editorAccountId"`
	WikiSummary     map[string]string `json:"wikiSummary,omitempty"`
	WikiDescription map[string]string `json:"wikiDescription,omitempty"`
	CoverKey        string            `json:"coverKey,omitempty"`
	EditComment     string            `json:"editComment,omitempty"`
	CreatedAt       string            `json:"createdAt,omitempty"`
}

func toTagWikiRevisionDTO(r api.WikiRevision) TagWikiRevisionDTO {
	return TagWikiRevisionDTO{
		TagID:           r.TagID,
		RevisionNumber:  r.RevisionNumber,
		EditorAccountID: r.EditorAccountID,
		WikiSummary:     r.WikiSummary,
		WikiDescription: r.WikiDescription,
		CoverKey:        r.CoverKey,
		EditComment:     r.EditComment,
		CreatedAt:       formatMillis(r.CreatedAt),
	}
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toLocalizedNames(names []api.LocalizedName) []LocalizedNameDTO {
	out := make([]LocalizedNameDTO, 0, len(names))
	for _, n := range names {
		out = append(out, LocalizedNameDTO{
			Locale:      n.Locale,
			PrimaryName: n.PrimaryName,
			Aliases:     n.Aliases,
		})
	}
	return out
}

func toTagData(t api.Tag) TagData {
	return TagData{
		TagID:           t.TagID,
		DefaultLocale:   t.DefaultLocale,
		DisplayName:     t.DisplayName,
		DisplayLocale:   t.DisplayLocale,
		Names:           toLocalizedNames(t.Names),
		CoverKey:        t.CoverKey,
		ParentTagIDs:    t.ParentTagIDs,
		MergedIntoTagID: t.MergedIntoTagID,
		Locked:          t.Locked,
		UsageCount:      t.UsageCount,
		SubscriberCount: t.SubscriberCount,
		CreatedAt:       formatMillis(t.CreatedAt),
		UpdatedAt:       formatMillis(t.UpdatedAt),
	}
}

func toTagRelations(tags []api.Tag) []TagRelationDTO {
	out := make([]TagRelationDTO, 0, len(tags))
	for _, t := range tags {
		out = append(out, TagRelationDTO{
			TagID:           t.TagID,
			DefaultLocale:   t.DefaultLocale,
			DisplayName:     t.DisplayName,
			DisplayLocale:   t.DisplayLocale,
			MergedIntoTagID: t.MergedIntoTagID,
			Locked:          t.Locked,
		})
	}
	return out
}

func toSubscribedTagItem(s api.SubscribedTag, accepted []string) SubscribedTagItemDTO {
	summary, summaryLocale := api.ProjectLocalizedText(s.Tag.WikiSummary, s.Tag.DefaultLocale, accepted)
	return SubscribedTagItemDTO{
		TagID:             s.Tag.TagID,
		DefaultLocale:     s.Tag.DefaultLocale,
		DisplayName:       s.Tag.DisplayName,
		DisplayLocale:     s.Tag.DisplayLocale,
		WikiSummary:       summary,
		WikiSummaryLocale: summaryLocale,
		CoverKey:          s.Tag.CoverKey,
		UsageCount:        s.Tag.UsageCount,
		SubscriberCount:   s.Tag.SubscriberCount,
		SubscribedAt:      formatMillis(s.SubscribedAt),
	}
}

func toFeaturedWorkItems(works []api.TagFeaturedWork) []FeaturedWorkItemDTO {
	out := make([]FeaturedWorkItemDTO, 0, len(works))
	for _, w := range works {
		out = append(out, FeaturedWorkItemDTO{
			Kind:    w.Kind,
			ID:      w.ID,
			Order:   w.Order,
			AddedBy: w.AddedBy,
			AddedAt: formatMillis(w.AddedAt),
		})
	}
	return out
}

package httpapi

import (
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/diff"
)

type TOCItemDTO struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}

type TagCardDTO struct {
	TagID           int64  `json:"tagId"`
	CanonicalTagID  int64  `json:"canonicalTagId"`
	DefaultLocale   string `json:"defaultLocale,omitempty"`
	DisplayName     string `json:"displayName"`
	MergedIntoTagID int64  `json:"mergedIntoTagId,omitempty"`
	Locked          bool   `json:"locked"`
}

type AuthorCardDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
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

type DiffResultDTO struct {
	TitleChanged   bool             `json:"titleChanged"`
	SummaryChanged bool             `json:"summaryChanged"`
	AliasesChanged bool             `json:"aliasesChanged"`
	TagsChanged    bool             `json:"tagsChanged"`
	Segments       []DiffSegmentDTO `json:"segments"`
	Summary        DiffSummaryDTO   `json:"summary"`
}

type EntrySummaryDTO struct {
	EntryID         string         `json:"entryId"`
	Slug            string         `json:"slug"`
	Title           string         `json:"title"`
	Aliases         []string       `json:"aliases"`
	Summary         string         `json:"summary"`
	CoverKey        string         `json:"coverKey,omitempty"`
	TagIDs          []int64        `json:"tagIds"`
	Tags            []TagCardDTO   `json:"tags"`
	Category        string         `json:"category,omitempty"`
	CurrentRevision int            `json:"currentRevision"`
	CreatorUID      int64          `json:"creatorUid"`
	Creator         *AuthorCardDTO `json:"creator,omitempty"`
	LastEditorUID   int64          `json:"lastEditorUid"`
	LastEditor      *AuthorCardDTO `json:"lastEditor,omitempty"`
	Locked          bool           `json:"locked"`
	LockReason      string         `json:"lockReason,omitempty"`
	LockedAt        string         `json:"lockedAt,omitempty"`
	Status          string         `json:"status"`
	CreatedAt       string         `json:"createdAt"`
	UpdatedAt       string         `json:"updatedAt"`
}

type EntryDetailDTO struct {
	EntrySummaryDTO
	BodyMarkdown string       `json:"bodyMarkdown"`
	BodyHTML     string       `json:"bodyHtml"`
	TOC          []TOCItemDTO `json:"toc"`
	ImageKeys    []string     `json:"imageKeys"`
}

type CreateEntryRequest struct {
	Slug          string   `json:"slug"`
	Title         string   `json:"title"`
	Aliases       []string `json:"aliases"`
	Summary       string   `json:"summary"`
	BodyMarkdown  string   `json:"bodyMarkdown"`
	CoverKey      string   `json:"coverKey"`
	ImageKeys     []string `json:"imageKeys"`
	TagIDs        []int64  `json:"tagIds"`
	Category      string   `json:"category"`
	ChangeSummary string   `json:"changeSummary"`
}

type ImageUploadSessionRequest struct {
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

type CreateProposalRequest struct {
	BaseRevision         int       `json:"baseRevision"`
	ProposedTitle        *string   `json:"proposedTitle"`
	ProposedSummary      *string   `json:"proposedSummary"`
	ProposedAliases      *[]string `json:"proposedAliases"`
	ProposedBodyMarkdown *string   `json:"proposedBodyMarkdown"`
	ProposedTagIDs       *[]int64  `json:"proposedTagIds"`
	ChangeSummary        string    `json:"changeSummary"`
}

type ProposalSummaryDTO struct {
	ProposalID      string         `json:"proposalId"`
	EntryID         string         `json:"entryId"`
	EntrySlug       string         `json:"entrySlug,omitempty"`
	EntryTitle      string         `json:"entryTitle,omitempty"`
	CurrentRevision int            `json:"currentRevision,omitempty"`
	IsStale         bool           `json:"isStale,omitempty"`
	BaseRevision    int            `json:"baseRevision"`
	ProposerUID     int64          `json:"proposerUid"`
	Proposer        *AuthorCardDTO `json:"proposer,omitempty"`
	ProposedTitle   string         `json:"proposedTitle"`
	ProposedSummary string         `json:"proposedSummary"`
	ProposedAliases []string       `json:"proposedAliases"`
	ProposedTagIDs  []int64        `json:"proposedTagIds"`
	ProposedTags    []TagCardDTO   `json:"proposedTags"`
	ChangeSummary   string         `json:"changeSummary,omitempty"`
	Status          string         `json:"status"`
	ReviewNote      string         `json:"reviewNote,omitempty"`
	MergedRevision  int            `json:"mergedRevision,omitempty"`
	CreatedAt       string         `json:"createdAt"`
	ReviewedAt      string         `json:"reviewedAt,omitempty"`
}

type ProposalDetailDTO struct {
	ProposalSummaryDTO
	ProposedBodyMarkdown string        `json:"proposedBodyMarkdown"`
	CurrentRevision      int           `json:"currentRevision"`
	IsStale              bool          `json:"isStale"`
	DiffFromBase         DiffResultDTO `json:"diffFromBase"`
	DiffFromCurrent      DiffResultDTO `json:"diffFromCurrent"`
}

type ApproveProposalRequest struct {
	ReviewNote string `json:"reviewNote"`
	ForceMerge bool   `json:"forceMerge"`
}

type ApproveProposalResponseDTO struct {
	Proposal ProposalSummaryDTO `json:"proposal"`
	Entry    EntryDetailDTO     `json:"entry"`
	Revision RevisionDetailDTO  `json:"revision"`
}

type RejectProposalRequest struct {
	ReviewNote string `json:"reviewNote"`
}

type RevisionSummaryDTO struct {
	EntryID              string         `json:"entryId"`
	RevisionNumber       int            `json:"revisionNumber"`
	Title                string         `json:"title"`
	Summary              string         `json:"summary"`
	Aliases              []string       `json:"aliases"`
	TagIDs               []int64        `json:"tagIds"`
	EditorUID            int64          `json:"editorUid"`
	Editor               *AuthorCardDTO `json:"editor,omitempty"`
	ProposalID           string         `json:"proposalId,omitempty"`
	RollbackFromRevision int            `json:"rollbackFromRevision,omitempty"`
	ChangeSummary        string         `json:"changeSummary,omitempty"`
	CreatedAt            string         `json:"createdAt"`
}

type RevisionDetailDTO struct {
	RevisionSummaryDTO
	BodyMarkdown string       `json:"bodyMarkdown"`
	BodyHTML     string       `json:"bodyHtml"`
	TOC          []TOCItemDTO `json:"toc"`
	ImageKeys    []string     `json:"imageKeys"`
}

type RevisionDiffDTO struct {
	EntryID      string        `json:"entryId"`
	Slug         string        `json:"slug"`
	FromRevision int           `json:"fromRevision"`
	ToRevision   int           `json:"toRevision"`
	Diff         DiffResultDTO `json:"diff"`
}

type RollbackEntryRequest struct {
	TargetRevision int    `json:"targetRevision"`
	Reason         string `json:"reason"`
}

type RollbackResponseDTO struct {
	Entry    EntryDetailDTO    `json:"entry"`
	Revision RevisionDetailDTO `json:"revision"`
}

type LockEntryRequest struct {
	Reason string `json:"reason"`
}

type BatchGlossaryRequest struct {
	Keys []string `json:"keys"`
}

type GlossaryCardDTO struct {
	EntryID       string   `json:"entryId"`
	Slug          string   `json:"slug"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Aliases       []string `json:"aliases"`
	CanonicalPath string   `json:"canonicalPath"`
	Locked        bool     `json:"locked"`
}

type BatchGlossaryResponseDTO struct {
	Items map[string]GlossaryCardDTO `json:"items"`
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

func toTOCItemDTOs(in []api.TOCItem) []TOCItemDTO {
	out := make([]TOCItemDTO, len(in))
	for i, item := range in {
		out[i] = TOCItemDTO{
			ID:    item.ID,
			Level: item.Level,
			Text:  item.Text,
		}
	}
	return out
}

func toTagCardDTOs(ids []int64, resolved map[int64]ResolvedTagCard) []TagCardDTO {
	out := make([]TagCardDTO, 0, len(ids))
	for _, id := range ids {
		card, ok := resolved[id]
		if !ok {
			continue
		}
		out = append(out, TagCardDTO{
			TagID:           card.TagID,
			CanonicalTagID:  card.CanonicalTagID,
			DefaultLocale:   card.DefaultLocale,
			DisplayName:     card.DisplayName,
			MergedIntoTagID: card.MergedIntoTagID,
			Locked:          card.Locked,
		})
	}
	return out
}

func toDiffResultDTO(res diff.Result) DiffResultDTO {
	segs := make([]DiffSegmentDTO, len(res.Segments))
	for i, seg := range res.Segments {
		segs[i] = DiffSegmentDTO{Op: seg.Op, Text: seg.Text}
	}
	return DiffResultDTO{
		TitleChanged:   res.TitleChanged,
		SummaryChanged: res.SummaryChanged,
		AliasesChanged: res.AliasesChanged,
		TagsChanged:    res.TagsChanged,
		Segments:       segs,
		Summary: DiffSummaryDTO{
			AddedChars:     res.Summary.AddedChars,
			RemovedChars:   res.Summary.RemovedChars,
			UnchangedChars: res.Summary.UnchangedChars,
			AddedLines:     res.Summary.AddedLines,
			RemovedLines:   res.Summary.RemovedLines,
			ChangeCount:    res.Summary.ChangeCount,
		},
	}
}

func toEntrySummary(e api.Entry, profiles map[string]ProfileCard, tagCards map[int64]ResolvedTagCard) EntrySummaryDTO {
	aliases := slices.Clone(e.Aliases)
	if aliases == nil {
		aliases = []string{}
	}
	tagIDs := slices.Clone(e.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	creatorCard, hasCreator := profiles[e.CreatorAccountID]
	editorCard, hasEditor := profiles[e.LastEditorAccountID]
	return EntrySummaryDTO{
		EntryID:         e.EntryID,
		Slug:            e.Slug,
		Title:           e.Title,
		Aliases:         aliases,
		Summary:         e.Summary,
		CoverKey:        e.CoverKey,
		TagIDs:          tagIDs,
		Tags:            toTagCardDTOs(tagIDs, tagCards),
		Category:        e.Category,
		CurrentRevision: e.CurrentRevision,
		CreatorUID:      e.CreatorUID,
		Creator:         toAuthorCard(creatorCard, hasCreator),
		LastEditorUID:   e.LastEditorUID,
		LastEditor:      toAuthorCard(editorCard, hasEditor),
		Locked:          e.Locked,
		LockReason:      e.LockReason,
		LockedAt:        formatMillis(e.LockedAt),
		Status:          e.Status,
		CreatedAt:       formatMillis(e.CreatedAt),
		UpdatedAt:       formatMillis(e.UpdatedAt),
	}
}

func toEntryDetail(e api.Entry, profiles map[string]ProfileCard, tagCards map[int64]ResolvedTagCard) EntryDetailDTO {
	imgKeys := slices.Clone(e.ImageKeys)
	if imgKeys == nil {
		imgKeys = []string{}
	}
	return EntryDetailDTO{
		EntrySummaryDTO: toEntrySummary(e, profiles, tagCards),
		BodyMarkdown:    e.BodyMarkdown,
		BodyHTML:        e.BodyHTML,
		TOC:             toTOCItemDTOs(e.TOC),
		ImageKeys:       imgKeys,
	}
}

func toProposalSummary(p api.Proposal, profiles map[string]ProfileCard, tagCards map[int64]ResolvedTagCard) ProposalSummaryDTO {
	aliases := slices.Clone(p.ProposedAliases)
	if aliases == nil {
		aliases = []string{}
	}
	tagIDs := slices.Clone(p.ProposedTagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	card, ok := profiles[p.ProposerAccountID]
	return ProposalSummaryDTO{
		ProposalID:      p.ProposalID,
		EntryID:         p.EntryID,
		BaseRevision:    p.BaseRevision,
		ProposerUID:     p.ProposerUID,
		Proposer:        toAuthorCard(card, ok),
		ProposedTitle:   p.ProposedTitle,
		ProposedSummary: p.ProposedSummary,
		ProposedAliases: aliases,
		ProposedTagIDs:  tagIDs,
		ProposedTags:    toTagCardDTOs(tagIDs, tagCards),
		ChangeSummary:   p.ChangeSummary,
		Status:          p.Status,
		ReviewNote:      p.ReviewNote,
		MergedRevision:  p.MergedRevision,
		CreatedAt:       formatMillis(p.CreatedAt),
		ReviewedAt:      formatMillis(p.ReviewedAt),
	}
}

func toRevisionSummary(r api.Revision, profiles map[string]ProfileCard) RevisionSummaryDTO {
	aliases := slices.Clone(r.Aliases)
	if aliases == nil {
		aliases = []string{}
	}
	tagIDs := slices.Clone(r.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	card, ok := profiles[r.EditorAccountID]
	return RevisionSummaryDTO{
		EntryID:              r.EntryID,
		RevisionNumber:       r.RevisionNumber,
		Title:                r.Title,
		Summary:              r.Summary,
		Aliases:              aliases,
		TagIDs:               tagIDs,
		EditorUID:            r.EditorUID,
		Editor:               toAuthorCard(card, ok),
		ProposalID:           r.ProposalID,
		RollbackFromRevision: r.RollbackFromRevision,
		ChangeSummary:        r.ChangeSummary,
		CreatedAt:            formatMillis(r.CreatedAt),
	}
}

func toRevisionDetail(r api.Revision, profiles map[string]ProfileCard) RevisionDetailDTO {
	imgKeys := slices.Clone(r.ImageKeys)
	if imgKeys == nil {
		imgKeys = []string{}
	}
	return RevisionDetailDTO{
		RevisionSummaryDTO: toRevisionSummary(r, profiles),
		BodyMarkdown:       r.BodyMarkdown,
		BodyHTML:           r.BodyHTML,
		TOC:                toTOCItemDTOs(r.TOC),
		ImageKeys:          imgKeys,
	}
}

func toGlossaryCardDTO(c api.GlossaryCard) GlossaryCardDTO {
	aliases := slices.Clone(c.Aliases)
	if aliases == nil {
		aliases = []string{}
	}
	return GlossaryCardDTO{
		EntryID:       c.EntryID,
		Slug:          c.Slug,
		Title:         c.Title,
		Summary:       c.Summary,
		Aliases:       aliases,
		CanonicalPath: c.CanonicalPath,
		Locked:        c.Locked,
	}
}

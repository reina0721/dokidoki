package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
)

type tocItemDoc struct {
	ID    string `store:"id"`
	Level int    `store:"level"`
	Text  string `store:"text"`
}

type entryDoc struct {
	EntryID             string       `store:"entryId"`
	Slug                string       `store:"slug"`
	Title               string       `store:"title"`
	Aliases             []string     `store:"aliases"`
	Summary             string       `store:"summary"`
	BodyMarkdown        string       `store:"bodyMarkdown"`
	BodyHTML            string       `store:"bodyHtml"`
	TOC                 []tocItemDoc `store:"toc"`
	CoverKey            string       `store:"coverKey,omitempty"`
	ImageKeys           []string     `store:"imageKeys,omitempty"`
	TagIDs              []int64      `store:"tagIds"`
	Category            string       `store:"category"`
	CurrentRevision     int          `store:"currentRevision"`
	CreatorAccountID    string       `store:"creatorAccountId"`
	CreatorUID          int64        `store:"creatorUid"`
	LastEditorAccountID string       `store:"lastEditorAccountId"`
	LastEditorUID       int64        `store:"lastEditorUid"`
	Locked              bool         `store:"locked"`
	LockReason          string       `store:"lockReason,omitempty"`
	LockedByAccountID   string       `store:"lockedByAccountId,omitempty"`
	LockedAt            int64        `store:"lockedAt,omitempty"`
	Status              string       `store:"status"`
	CreatedAt           int64        `store:"createdAt"`
	UpdatedAt           int64        `store:"updatedAt"`
}

type proposalDoc struct {
	ProposalID           string   `store:"proposalId"`
	EntryID              string   `store:"entryId"`
	BaseRevision         int      `store:"baseRevision"`
	ProposerAccountID    string   `store:"proposerAccountId"`
	ProposerUID          int64    `store:"proposerUid"`
	ProposedTitle        string   `store:"proposedTitle"`
	ProposedSummary      string   `store:"proposedSummary"`
	ProposedAliases      []string `store:"proposedAliases"`
	ProposedBodyMarkdown string   `store:"proposedBodyMarkdown"`
	ProposedTagIDs       []int64  `store:"proposedTagIds"`
	ChangeSummary        string   `store:"changeSummary,omitempty"`
	Status               string   `store:"status"`
	ReviewerAccountID    string   `store:"reviewerAccountId,omitempty"`
	ReviewNote           string   `store:"reviewNote,omitempty"`
	MergedRevision       int      `store:"mergedRevision,omitempty"`
	CreatedAt            int64    `store:"createdAt"`
	ReviewedAt           int64    `store:"reviewedAt,omitempty"`
}

type revisionDoc struct {
	EntryID              string       `store:"entryId"`
	RevisionNumber       int          `store:"revisionNumber"`
	Title                string       `store:"title"`
	Summary              string       `store:"summary"`
	Aliases              []string     `store:"aliases"`
	BodyMarkdown         string       `store:"bodyMarkdown"`
	BodyHTML             string       `store:"bodyHtml"`
	TOC                  []tocItemDoc `store:"toc"`
	ImageKeys            []string     `store:"imageKeys,omitempty"`
	TagIDs               []int64      `store:"tagIds"`
	EditorAccountID      string       `store:"editorAccountId"`
	EditorUID            int64        `store:"editorUid"`
	ReviewerAccountID    string       `store:"reviewerAccountId,omitempty"`
	ProposalID           string       `store:"proposalId,omitempty"`
	RollbackFromRevision int          `store:"rollbackFromRevision,omitempty"`
	ChangeSummary        string       `store:"changeSummary,omitempty"`
	CreatedAt            int64        `store:"createdAt"`
}

type glossaryProjectionDoc struct {
	EntryID string   `store:"entryId"`
	Slug    string   `store:"slug"`
	Title   string   `store:"title"`
	Summary string   `store:"summary"`
	Aliases []string `store:"aliases"`
	Locked  bool     `store:"locked"`
}

func toTOCItemDocs(in []api.TOCItem) []tocItemDoc {
	out := make([]tocItemDoc, len(in))
	for i, item := range in {
		out[i] = tocItemDoc{
			ID:    item.ID,
			Level: item.Level,
			Text:  item.Text,
		}
	}
	return out
}

func fromTOCItemDocs(in []tocItemDoc) []api.TOCItem {
	out := make([]api.TOCItem, len(in))
	for i, item := range in {
		out[i] = api.TOCItem{
			ID:    item.ID,
			Level: item.Level,
			Text:  item.Text,
		}
	}
	return out
}

func toEntryDoc(e api.Entry) entryDoc {
	aliases := slices.Clone(e.Aliases)
	if aliases == nil {
		aliases = []string{}
	}
	tagIDs := slices.Clone(e.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return entryDoc{
		EntryID:             e.EntryID,
		Slug:                e.Slug,
		Title:               e.Title,
		Aliases:             aliases,
		Summary:             e.Summary,
		BodyMarkdown:        e.BodyMarkdown,
		BodyHTML:            e.BodyHTML,
		TOC:                 toTOCItemDocs(e.TOC),
		CoverKey:            e.CoverKey,
		ImageKeys:           slices.Clone(e.ImageKeys),
		TagIDs:              tagIDs,
		Category:            e.Category,
		CurrentRevision:     e.CurrentRevision,
		CreatorAccountID:    e.CreatorAccountID,
		CreatorUID:          e.CreatorUID,
		LastEditorAccountID: e.LastEditorAccountID,
		LastEditorUID:       e.LastEditorUID,
		Locked:              e.Locked,
		LockReason:          e.LockReason,
		LockedByAccountID:   e.LockedByAccountID,
		LockedAt:            e.LockedAt,
		Status:              e.Status,
		CreatedAt:           e.CreatedAt,
		UpdatedAt:           e.UpdatedAt,
	}
}

func fromEntryDoc(d entryDoc) api.Entry {
	e := api.Entry{
		EntryID:             d.EntryID,
		Slug:                d.Slug,
		Title:               d.Title,
		Aliases:             slices.Clone(d.Aliases),
		Summary:             d.Summary,
		BodyMarkdown:        d.BodyMarkdown,
		BodyHTML:            d.BodyHTML,
		TOC:                 fromTOCItemDocs(d.TOC),
		CoverKey:            d.CoverKey,
		ImageKeys:           slices.Clone(d.ImageKeys),
		TagIDs:              slices.Clone(d.TagIDs),
		Category:            d.Category,
		CurrentRevision:     d.CurrentRevision,
		CreatorAccountID:    d.CreatorAccountID,
		CreatorUID:          d.CreatorUID,
		LastEditorAccountID: d.LastEditorAccountID,
		LastEditorUID:       d.LastEditorUID,
		Locked:              d.Locked,
		LockReason:          d.LockReason,
		LockedByAccountID:   d.LockedByAccountID,
		LockedAt:            d.LockedAt,
		Status:              d.Status,
		CreatedAt:           d.CreatedAt,
		UpdatedAt:           d.UpdatedAt,
	}
	normalizeEntrySlices(&e)
	return e
}

func toProposalDoc(p api.Proposal) proposalDoc {
	aliases := slices.Clone(p.ProposedAliases)
	if aliases == nil {
		aliases = []string{}
	}
	tagIDs := slices.Clone(p.ProposedTagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return proposalDoc{
		ProposalID:           p.ProposalID,
		EntryID:              p.EntryID,
		BaseRevision:         p.BaseRevision,
		ProposerAccountID:    p.ProposerAccountID,
		ProposerUID:          p.ProposerUID,
		ProposedTitle:        p.ProposedTitle,
		ProposedSummary:      p.ProposedSummary,
		ProposedAliases:      aliases,
		ProposedBodyMarkdown: p.ProposedBodyMarkdown,
		ProposedTagIDs:       tagIDs,
		ChangeSummary:        p.ChangeSummary,
		Status:               p.Status,
		ReviewerAccountID:    p.ReviewerAccountID,
		ReviewNote:           p.ReviewNote,
		MergedRevision:       p.MergedRevision,
		CreatedAt:            p.CreatedAt,
		ReviewedAt:           p.ReviewedAt,
	}
}

func fromProposalDoc(d proposalDoc) api.Proposal {
	p := api.Proposal{
		ProposalID:           d.ProposalID,
		EntryID:              d.EntryID,
		BaseRevision:         d.BaseRevision,
		ProposerAccountID:    d.ProposerAccountID,
		ProposerUID:          d.ProposerUID,
		ProposedTitle:        d.ProposedTitle,
		ProposedSummary:      d.ProposedSummary,
		ProposedAliases:      slices.Clone(d.ProposedAliases),
		ProposedBodyMarkdown: d.ProposedBodyMarkdown,
		ProposedTagIDs:       slices.Clone(d.ProposedTagIDs),
		ChangeSummary:        d.ChangeSummary,
		Status:               d.Status,
		ReviewerAccountID:    d.ReviewerAccountID,
		ReviewNote:           d.ReviewNote,
		MergedRevision:       d.MergedRevision,
		CreatedAt:            d.CreatedAt,
		ReviewedAt:           d.ReviewedAt,
	}
	normalizeProposalSlices(&p)
	return p
}

func toRevisionDoc(r api.Revision) revisionDoc {
	aliases := slices.Clone(r.Aliases)
	if aliases == nil {
		aliases = []string{}
	}
	tagIDs := slices.Clone(r.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return revisionDoc{
		EntryID:              r.EntryID,
		RevisionNumber:       r.RevisionNumber,
		Title:                r.Title,
		Summary:              r.Summary,
		Aliases:              aliases,
		BodyMarkdown:         r.BodyMarkdown,
		BodyHTML:             r.BodyHTML,
		TOC:                  toTOCItemDocs(r.TOC),
		ImageKeys:            slices.Clone(r.ImageKeys),
		TagIDs:               tagIDs,
		EditorAccountID:      r.EditorAccountID,
		EditorUID:            r.EditorUID,
		ReviewerAccountID:    r.ReviewerAccountID,
		ProposalID:           r.ProposalID,
		RollbackFromRevision: r.RollbackFromRevision,
		ChangeSummary:        r.ChangeSummary,
		CreatedAt:            r.CreatedAt,
	}
}

func fromRevisionDoc(d revisionDoc) api.Revision {
	r := api.Revision{
		EntryID:              d.EntryID,
		RevisionNumber:       d.RevisionNumber,
		Title:                d.Title,
		Summary:              d.Summary,
		Aliases:              slices.Clone(d.Aliases),
		BodyMarkdown:         d.BodyMarkdown,
		BodyHTML:             d.BodyHTML,
		TOC:                  fromTOCItemDocs(d.TOC),
		ImageKeys:            slices.Clone(d.ImageKeys),
		TagIDs:               slices.Clone(d.TagIDs),
		EditorAccountID:      d.EditorAccountID,
		EditorUID:            d.EditorUID,
		ReviewerAccountID:    d.ReviewerAccountID,
		ProposalID:           d.ProposalID,
		RollbackFromRevision: d.RollbackFromRevision,
		ChangeSummary:        d.ChangeSummary,
		CreatedAt:            d.CreatedAt,
	}
	normalizeRevisionSlices(&r)
	return r
}

func normalizeEntrySlices(e *api.Entry) {
	if e.Aliases == nil {
		e.Aliases = []string{}
	}
	if e.TOC == nil {
		e.TOC = []api.TOCItem{}
	}
	if e.ImageKeys == nil {
		e.ImageKeys = []string{}
	}
	if e.TagIDs == nil {
		e.TagIDs = []int64{}
	}
}

func normalizeProposalSlices(p *api.Proposal) {
	if p.ProposedAliases == nil {
		p.ProposedAliases = []string{}
	}
	if p.ProposedTagIDs == nil {
		p.ProposedTagIDs = []int64{}
	}
}

func normalizeRevisionSlices(r *api.Revision) {
	if r.Aliases == nil {
		r.Aliases = []string{}
	}
	if r.TOC == nil {
		r.TOC = []api.TOCItem{}
	}
	if r.ImageKeys == nil {
		r.ImageKeys = []string{}
	}
	if r.TagIDs == nil {
		r.TagIDs = []int64{}
	}
}

package contributions

import (
	"encoding/json"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
)

type exportTOCItem struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}

type exportEntry struct {
	EntryID             string          `json:"entryId"`
	Slug                string          `json:"slug"`
	Title               string          `json:"title"`
	Aliases             []string        `json:"aliases"`
	Summary             string          `json:"summary"`
	BodyMarkdown        string          `json:"bodyMarkdown"`
	BodyHTML            string          `json:"bodyHtml"`
	TOC                 []exportTOCItem `json:"toc"`
	CoverKey            string          `json:"coverKey,omitempty"`
	ImageKeys           []string        `json:"imageKeys,omitempty"`
	TagIDs              []int64         `json:"tagIds"`
	Category            string          `json:"category"`
	CurrentRevision     int             `json:"currentRevision"`
	CreatorAccountID    string          `json:"creatorAccountId"`
	LastEditorAccountID string          `json:"lastEditorAccountId"`
	Locked              bool            `json:"locked"`
	LockReason          string          `json:"lockReason,omitempty"`
	Status              string          `json:"status"`
	CreatedAt           int64           `json:"createdAt"`
	UpdatedAt           int64           `json:"updatedAt"`
}

type exportProposal struct {
	ProposalID           string   `json:"proposalId"`
	EntryID              string   `json:"entryId"`
	BaseRevision         int      `json:"baseRevision"`
	ProposerAccountID    string   `json:"proposerAccountId"`
	ProposerUID          int64    `json:"proposerUid"`
	ProposedTitle        string   `json:"proposedTitle"`
	ProposedSummary      string   `json:"proposedSummary"`
	ProposedAliases      []string `json:"proposedAliases"`
	ProposedBodyMarkdown string   `json:"proposedBodyMarkdown"`
	ProposedTagIDs       []int64  `json:"proposedTagIds"`
	ChangeSummary        string   `json:"changeSummary,omitempty"`
	Status               string   `json:"status"`
	ReviewerAccountID    string   `json:"reviewerAccountId,omitempty"`
	ReviewNote           string   `json:"reviewNote,omitempty"`
	MergedRevision       int      `json:"mergedRevision,omitempty"`
	CreatedAt            int64    `json:"createdAt"`
	ReviewedAt           int64    `json:"reviewedAt,omitempty"`
}

type exportRevision struct {
	EntryID              string   `json:"entryId"`
	RevisionNumber       int      `json:"revisionNumber"`
	Title                string   `json:"title"`
	Summary              string   `json:"summary"`
	Aliases              []string `json:"aliases"`
	BodyMarkdown         string   `json:"bodyMarkdown"`
	TagIDs               []int64  `json:"tagIds"`
	EditorAccountID      string   `json:"editorAccountId"`
	ReviewerAccountID    string   `json:"reviewerAccountId,omitempty"`
	ProposalID           string   `json:"proposalId,omitempty"`
	RollbackFromRevision int      `json:"rollbackFromRevision,omitempty"`
	ChangeSummary        string   `json:"changeSummary,omitempty"`
	CreatedAt            int64    `json:"createdAt"`
}

type exportBundle struct {
	CreatedEntries []exportEntry    `json:"createdEntries"`
	Proposals      []exportProposal `json:"proposals"`
	Revisions      []exportRevision `json:"revisions"`
}

func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	entries := make([]exportEntry, len(bundle.CreatedEntries))
	for i, e := range bundle.CreatedEntries {
		toc := make([]exportTOCItem, len(e.TOC))
		for j, t := range e.TOC {
			toc[j] = exportTOCItem{ID: t.ID, Level: t.Level, Text: t.Text}
		}
		aliases := slices.Clone(e.Aliases)
		if aliases == nil {
			aliases = []string{}
		}
		tagIDs := slices.Clone(e.TagIDs)
		if tagIDs == nil {
			tagIDs = []int64{}
		}
		entries[i] = exportEntry{
			EntryID:             e.EntryID,
			Slug:                e.Slug,
			Title:               e.Title,
			Aliases:             aliases,
			Summary:             e.Summary,
			BodyMarkdown:        e.BodyMarkdown,
			BodyHTML:            e.BodyHTML,
			TOC:                 toc,
			CoverKey:            e.CoverKey,
			ImageKeys:           slices.Clone(e.ImageKeys),
			TagIDs:              tagIDs,
			Category:            e.Category,
			CurrentRevision:     e.CurrentRevision,
			CreatorAccountID:    e.CreatorAccountID,
			LastEditorAccountID: e.LastEditorAccountID,
			Locked:              e.Locked,
			LockReason:          e.LockReason,
			Status:              e.Status,
			CreatedAt:           e.CreatedAt,
			UpdatedAt:           e.UpdatedAt,
		}
	}

	proposals := make([]exportProposal, len(bundle.Proposals))
	for i, p := range bundle.Proposals {
		aliases := slices.Clone(p.ProposedAliases)
		if aliases == nil {
			aliases = []string{}
		}
		tagIDs := slices.Clone(p.ProposedTagIDs)
		if tagIDs == nil {
			tagIDs = []int64{}
		}
		proposals[i] = exportProposal{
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

	revisions := make([]exportRevision, len(bundle.Revisions))
	for i, r := range bundle.Revisions {
		aliases := slices.Clone(r.Aliases)
		if aliases == nil {
			aliases = []string{}
		}
		tagIDs := slices.Clone(r.TagIDs)
		if tagIDs == nil {
			tagIDs = []int64{}
		}
		revisions[i] = exportRevision{
			EntryID:              r.EntryID,
			RevisionNumber:       r.RevisionNumber,
			Title:                r.Title,
			Summary:              r.Summary,
			Aliases:              aliases,
			BodyMarkdown:         r.BodyMarkdown,
			TagIDs:               tagIDs,
			EditorAccountID:      r.EditorAccountID,
			ReviewerAccountID:    r.ReviewerAccountID,
			ProposalID:           r.ProposalID,
			RollbackFromRevision: r.RollbackFromRevision,
			ChangeSummary:        r.ChangeSummary,
			CreatedAt:            r.CreatedAt,
		}
	}

	return json.MarshalIndent(exportBundle{
		CreatedEntries: entries,
		Proposals:      proposals,
		Revisions:      revisions,
	}, "", "  ")
}

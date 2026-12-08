// Package api defines domain models, sentinel errors, cross-leaf glossary ports,
// and storage contracts for the crowdsourced community wiki domain leaf.
package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	StatusPublished = "published"
	StatusRemoved   = "removed"

	ProposalStatusPending   = "pending"
	ProposalStatusApproved  = "approved"
	ProposalStatusRejected  = "rejected"
	ProposalStatusWithdrawn = "withdrawn"

	PurposeWikiImage = "wiki-image"
)

var (
	ErrNotFound                = errors.New("wiki entry not found")
	ErrSlugExists              = errors.New("wiki slug already exists")
	ErrEntryLocked             = errors.New("wiki entry is locked")
	ErrRevisionNotFound        = errors.New("wiki revision not found")
	ErrRevisionConflict        = errors.New("wiki revision conflict")
	ErrProposalNotFound        = errors.New("wiki proposal not found")
	ErrProposalNotPending      = errors.New("wiki proposal is not pending")
	ErrTooManyPendingProposals = errors.New("pending wiki proposal limit reached")
	ErrForbidden               = errors.New("wiki action forbidden")
	ErrAssetOwnershipMismatch  = errors.New("asset ownership mismatch")
)

// TOCItem represents one heading entry extracted for the entry table of contents.
type TOCItem struct {
	ID    string
	Level int
	Text  string
}

// Entry is the canonical persisted representation of a community wiki entry.
type Entry struct {
	EntryID             string
	Slug                string
	Title               string
	Aliases             []string
	Summary             string
	BodyMarkdown        string
	BodyHTML            string
	TOC                 []TOCItem
	CoverKey            string
	ImageKeys           []string
	TagIDs              []int64
	Category            string
	CurrentRevision     int
	CreatorAccountID    string
	CreatorUID          int64
	LastEditorAccountID string
	LastEditorUID       int64
	Locked              bool
	LockReason          string
	LockedByAccountID   string
	LockedAt            int64
	Status              string
	CreatedAt           int64
	UpdatedAt           int64
}

// Proposal is a collaborator-submitted edit proposal targeting an entry revision.
type Proposal struct {
	ProposalID           string
	EntryID              string
	BaseRevision         int
	ProposerAccountID    string
	ProposerUID          int64
	ProposedTitle        string
	ProposedSummary      string
	ProposedAliases      []string
	ProposedBodyMarkdown string
	ProposedTagIDs       []int64
	ChangeSummary        string
	Status               string
	ReviewerAccountID    string
	ReviewNote           string
	MergedRevision       int
	CreatedAt            int64
	ReviewedAt           int64
}

// Revision is an immutable append-only snapshot stored in wiki-revisions.
type Revision struct {
	EntryID              string
	RevisionNumber       int
	Title                string
	Summary              string
	Aliases              []string
	BodyMarkdown         string
	BodyHTML             string
	TOC                  []TOCItem
	ImageKeys            []string
	TagIDs               []int64
	EditorAccountID      string
	EditorUID            int64
	ReviewerAccountID    string
	ProposalID           string
	RollbackFromRevision int
	ChangeSummary        string
	CreatedAt            int64
}

// GlossaryCard is the narrow cross-leaf projection for wiki.glossary@1.0.0.
type GlossaryCard = struct {
	EntryID       string
	Slug          string
	Title         string
	Summary       string
	Aliases       []string
	CanonicalPath string
	Locked        bool
}

// GlossaryReader is the narrow cross-leaf port provided as wiki.glossary@1.0.0.
type GlossaryReader interface {
	BatchGlossary(ctx context.Context, keys []string) (map[string]GlossaryCard, error)
}

// CreateEntryInput carries validated fields to create a wiki entry and revision #1 atomically.
type CreateEntryInput struct {
	Slug             string
	Title            string
	Aliases          []string
	Summary          string
	BodyMarkdown     string
	BodyHTML         string
	TOC              []TOCItem
	CoverKey         string
	ImageKeys        []string
	TagIDs           []int64
	Category         string
	CreatorAccountID string
	CreatorUID       int64
	ChangeSummary    string
	Now              int64
}

// ListEntriesQuery carries public wiki entry list filters.
type ListEntriesQuery struct {
	Query    string
	Category string
	TagIDs   []int64
	Locked   *bool
	Page     int
	PageSize int
}

// CreateProposalInput carries validated fields for a collaborator edit proposal.
type CreateProposalInput struct {
	EntryID              string
	BaseRevision         int
	ProposerAccountID    string
	ProposerUID          int64
	ProposedTitle        string
	ProposedSummary      string
	ProposedAliases      []string
	ProposedBodyMarkdown string
	ProposedTagIDs       []int64
	ChangeSummary        string
	MaxPendingPerUser    int
	Now                  int64
}

// ApproveProposalInput carries rendered content and merge control flags for moderator approval.
type ApproveProposalInput struct {
	ProposalID        string
	ReviewerAccountID string
	ReviewNote        string
	ForceMerge        bool
	RenderedBodyHTML  string
	RenderedTOC       []TOCItem
	RenderedImageKeys []string
	Now               int64
}

// RejectProposalInput carries fields for moderator rejection of a pending proposal.
type RejectProposalInput struct {
	ProposalID        string
	ReviewerAccountID string
	ReviewNote        string
	Now               int64
}

// RollbackEntryInput carries fields for append-only moderator rollback to a historical revision.
type RollbackEntryInput struct {
	EntryRef         string
	TargetRevision   int
	ActorAccountID   string
	ActorUID         int64
	Reason           string
	RenderedBodyHTML string
	RenderedTOC      []TOCItem
	ImageKeys        []string
	Now              int64
}

// SetLockInput carries fields for locking or unlocking a wiki entry.
type SetLockInput struct {
	EntryRef       string
	Locked         bool
	LockReason     string
	ActorAccountID string
	Now            int64
}

// ExportBundle carries user-owned wiki data for personal data export.
type ExportBundle struct {
	CreatedEntries []Entry
	Proposals      []Proposal
	Revisions      []Revision
}

// Store is the persistence contract owned by domains.wiki.
type Store interface {
	GlossaryReader

	CreateEntry(ctx context.Context, in CreateEntryInput) (Entry, error)
	GetEntryByRef(ctx context.Context, entryRef string) (Entry, error)
	GetEntryByID(ctx context.Context, entryID string) (Entry, error)
	BatchGetEntriesByRef(ctx context.Context, refs []string) (map[string]Entry, error)
	ListEntries(ctx context.Context, q ListEntriesQuery) ([]Entry, int64, error)

	CreateProposal(ctx context.Context, in CreateProposalInput) (Proposal, error)
	GetProposal(ctx context.Context, proposalID string) (Proposal, error)
	ListProposals(ctx context.Context, entryID, status string, page, pageSize int) ([]Proposal, int64, error)
	WithdrawProposal(ctx context.Context, proposalID, actorAccountID string, now int64) error
	ApproveProposal(ctx context.Context, in ApproveProposalInput) (Proposal, Entry, Revision, error)
	RejectProposal(ctx context.Context, in RejectProposalInput) (Proposal, error)

	ListRevisions(ctx context.Context, entryID string, page, pageSize int) ([]Revision, int64, error)
	GetRevision(ctx context.Context, entryID string, revisionNumber int) (Revision, error)
	RollbackEntry(ctx context.Context, in RollbackEntryInput) (Entry, Revision, error)

	SetEntryLock(ctx context.Context, in SetLockInput) (Entry, error)
	SetEntryStatus(ctx context.Context, entryRef, status string, now int64) (Entry, error)

	SearchLocalEntries(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error)
	ListEntriesByTagIDs(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error)
	CountEntriesByTagIDs(ctx context.Context, tagIDs []int64) (int64, error)

	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/config"
)

const (
	glossaryCacheName       = "wiki-glossary"
	glossaryCacheMaxEntries = 8192
	glossaryDefaultTTL      = 60 * time.Second
	glossaryNegativeMaxTTL  = 15 * time.Second
)

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

type cachedGlossary struct {
	found bool
	card  api.GlossaryCard
}

// WikiStore implements api.Store and api.GlossaryReader over the private wiki collections.
type WikiStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	RuntimeCfg runtimecfg.Reader
	References AssetReferences

	glossaryCache hotcache.Namespace
}

// InitCache configures the bounded L1 hotcache namespace "wiki-glossary".
func (s *WikiStore) InitCache(factory hotcache.Factory) error {
	if factory == nil {
		return nil
	}
	ns, err := factory.Namespace(hotcache.Spec{
		Name:       glossaryCacheName,
		MaxEntries: glossaryCacheMaxEntries,
		DefaultTTL: glossaryDefaultTTL,
	})
	if err != nil {
		return err
	}
	s.glossaryCache = ns
	return nil
}

func (s *WikiStore) store() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("wiki datastore unavailable")
	}
	return s.Store, nil
}

func (s *WikiStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *WikiStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func imageSlotName(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "image/" + hex.EncodeToString(sum[:])[:12]
}

// attachNewEntryAssets attaches newly added cover/image assets outside any database transaction
// to uphold single-domain transaction boundaries and avoid cross-domain write-lock deadlocks.
// If any attachment fails, previously attached slots from this call are detached before returning.
func (s *WikiStore) attachNewEntryAssets(ctx context.Context, owner, entryID, oldCover, newCover string, oldImages, newImages []string) (attachedCover bool, attachedImages []string, err error) {
	if s.References == nil || owner == "" {
		return false, nil, nil
	}
	entity := "wiki-entry/" + entryID
	if newCover != oldCover && newCover != "" {
		if attachErr := s.References.Attach(ctx, owner, api.PurposeWikiImage, entity, "cover", newCover); attachErr != nil {
			return false, nil, mapAssetRefError(attachErr)
		}
		attachedCover = true
	}

	oldSet := make(map[string]struct{}, len(oldImages))
	for _, key := range oldImages {
		if key != "" {
			oldSet[key] = struct{}{}
		}
	}
	seenNew := make(map[string]struct{}, len(newImages))
	for _, key := range newImages {
		if key == "" {
			continue
		}
		if _, dup := seenNew[key]; dup {
			continue
		}
		seenNew[key] = struct{}{}
		if _, existed := oldSet[key]; !existed {
			if attachErr := s.References.Attach(ctx, owner, api.PurposeWikiImage, entity, imageSlotName(key), key); attachErr != nil {
				s.rollbackAttachedEntryAssets(ctx, owner, entryID, attachedCover, attachedImages)
				return false, nil, mapAssetRefError(attachErr)
			}
			attachedImages = append(attachedImages, key)
		}
	}
	return attachedCover, attachedImages, nil
}

func (s *WikiStore) rollbackAttachedEntryAssets(ctx context.Context, owner, entryID string, attachedCover bool, attachedImages []string) {
	if s.References == nil || owner == "" {
		return
	}
	entity := "wiki-entry/" + entryID
	if attachedCover {
		// Best-effort rollback of cover attachment when entry persistence fails.
		_ = s.References.Detach(ctx, owner, api.PurposeWikiImage, entity, "cover")
	}
	for _, key := range attachedImages {
		// Best-effort rollback of image attachments when entry persistence fails.
		_ = s.References.Detach(ctx, owner, api.PurposeWikiImage, entity, imageSlotName(key))
	}
}

func (s *WikiStore) detachRemovedEntryAssets(ctx context.Context, owner, entryID, oldCover, newCover string, oldImages, newImages []string) error {
	if s.References == nil || owner == "" {
		return nil
	}
	entity := "wiki-entry/" + entryID
	if oldCover != "" && newCover == "" {
		if err := s.References.Detach(ctx, owner, api.PurposeWikiImage, entity, "cover"); err != nil {
			return mapAssetRefError(err)
		}
	}
	newSet := make(map[string]struct{}, len(newImages))
	for _, key := range newImages {
		if key != "" {
			newSet[key] = struct{}{}
		}
	}
	seenOld := make(map[string]struct{}, len(oldImages))
	for _, key := range oldImages {
		if key == "" {
			continue
		}
		if _, dup := seenOld[key]; dup {
			continue
		}
		seenOld[key] = struct{}{}
		if _, kept := newSet[key]; !kept {
			if err := s.References.Detach(ctx, owner, api.PurposeWikiImage, entity, imageSlotName(key)); err != nil {
				return mapAssetRefError(err)
			}
		}
	}
	return nil
}

func (s *WikiStore) invalidateGlossary(entries ...api.Entry) {
	if s.glossaryCache == nil {
		return
	}
	for _, e := range entries {
		if e.EntryID != "" {
			s.glossaryCache.Delete(strings.ToLower(strings.TrimSpace(e.EntryID)))
		}
		if e.Slug != "" {
			s.glossaryCache.Delete(strings.ToLower(strings.TrimSpace(e.Slug)))
		}
		for _, alias := range e.Aliases {
			if norm := strings.ToLower(strings.TrimSpace(alias)); norm != "" {
				s.glossaryCache.Delete(norm)
			}
		}
	}
}

func cloneGlossaryCard(c api.GlossaryCard) api.GlossaryCard {
	aliases := slices.Clone(c.Aliases)
	if aliases == nil {
		aliases = []string{}
	}
	c.Aliases = aliases
	return c
}

func entryToGlossaryCard(entryID, slug, title, summary string, aliases []string, locked bool) api.GlossaryCard {
	cloned := slices.Clone(aliases)
	if cloned == nil {
		cloned = []string{}
	}
	return api.GlossaryCard{
		EntryID:       entryID,
		Slug:          slug,
		Title:         title,
		Summary:       summary,
		Aliases:       cloned,
		CanonicalPath: "/wiki/" + slug,
		Locked:        locked,
	}
}

// CreateEntry persists a new wiki entry and its initial revision #1 atomically in one transaction.
func (s *WikiStore) CreateEntry(ctx context.Context, in api.CreateEntryInput) (api.Entry, error) {
	ds, err := s.store()
	if err != nil {
		return api.Entry{}, err
	}
	now := s.nowMillis(in.Now)
	entryID, err := s.newUUID(now)
	if err != nil {
		return api.Entry{}, err
	}

	entry := api.Entry{
		EntryID:             entryID,
		Slug:                in.Slug,
		Title:               in.Title,
		Aliases:             slices.Clone(in.Aliases),
		Summary:             in.Summary,
		BodyMarkdown:        in.BodyMarkdown,
		BodyHTML:            in.BodyHTML,
		TOC:                 slices.Clone(in.TOC),
		CoverKey:            in.CoverKey,
		ImageKeys:           slices.Clone(in.ImageKeys),
		TagIDs:              slices.Clone(in.TagIDs),
		Category:            in.Category,
		CurrentRevision:     1,
		CreatorAccountID:    in.CreatorAccountID,
		CreatorUID:          in.CreatorUID,
		LastEditorAccountID: in.CreatorAccountID,
		LastEditorUID:       in.CreatorUID,
		Locked:              false,
		Status:              api.StatusPublished,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	normalizeEntrySlices(&entry)

	rev := api.Revision{
		EntryID:         entryID,
		RevisionNumber:  1,
		Title:           entry.Title,
		Summary:         entry.Summary,
		Aliases:         slices.Clone(entry.Aliases),
		BodyMarkdown:    entry.BodyMarkdown,
		BodyHTML:        entry.BodyHTML,
		TOC:             slices.Clone(entry.TOC),
		ImageKeys:       slices.Clone(entry.ImageKeys),
		TagIDs:          slices.Clone(entry.TagIDs),
		EditorAccountID: in.CreatorAccountID,
		EditorUID:       in.CreatorUID,
		ChangeSummary:   in.ChangeSummary,
		CreatedAt:       now,
	}
	normalizeRevisionSlices(&rev)

	attachedCover, attachedImages, err := s.attachNewEntryAssets(ctx, in.CreatorAccountID, entryID, "", entry.CoverKey, nil, entry.ImageKeys)
	if err != nil {
		return api.Entry{}, err
	}

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		if err := ds.Collection(entriesCollection).InsertOne(txCtx, toEntryDoc(entry)); err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
				return api.ErrSlugExists
			}
			return err
		}
		if err := ds.Collection(revisionsCollection).InsertOne(txCtx, toRevisionDoc(rev)); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		s.rollbackAttachedEntryAssets(ctx, in.CreatorAccountID, entryID, attachedCover, attachedImages)
		return api.Entry{}, err
	}
	s.invalidateGlossary(entry)
	return entry, nil
}

func (s *WikiStore) findEntryDocByRef(ctx context.Context, ds datastore.Store, entryRef string) (entryDoc, error) {
	raw := strings.TrimSpace(entryRef)
	if raw == "" {
		return entryDoc{}, api.ErrNotFound
	}
	lower := strings.ToLower(raw)
	orConds := []datastore.Filter{
		datastore.Eq("entryId", raw),
		datastore.Eq("slug", lower),
	}
	if lower != raw {
		orConds = append(orConds, datastore.Eq("entryId", lower))
	}
	var doc entryDoc
	if err := ds.Collection(entriesCollection).FindOne(ctx, datastore.Or(orConds...), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return entryDoc{}, api.ErrNotFound
		}
		return entryDoc{}, err
	}
	return doc, nil
}

// GetEntryByRef resolves a wiki entry by either its UUIDv7 entryId or normalized slug.
func (s *WikiStore) GetEntryByRef(ctx context.Context, entryRef string) (api.Entry, error) {
	ds, err := s.store()
	if err != nil {
		return api.Entry{}, err
	}
	doc, err := s.findEntryDocByRef(ctx, ds, entryRef)
	if err != nil {
		return api.Entry{}, err
	}
	return fromEntryDoc(doc), nil
}

// GetEntryByID resolves a wiki entry strictly by its UUIDv7 entryId.
func (s *WikiStore) GetEntryByID(ctx context.Context, entryID string) (api.Entry, error) {
	ds, err := s.store()
	if err != nil {
		return api.Entry{}, err
	}
	var doc entryDoc
	if err := ds.Collection(entriesCollection).FindOne(ctx, datastore.Eq("entryId", strings.TrimSpace(entryID)), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Entry{}, api.ErrNotFound
		}
		return api.Entry{}, err
	}
	return fromEntryDoc(doc), nil
}

// BatchGetEntriesByRef resolves multiple wiki entries keyed by requested entryId or slug.
func (s *WikiStore) BatchGetEntriesByRef(ctx context.Context, refs []string) (map[string]api.Entry, error) {
	out := make(map[string]api.Entry, len(refs))
	if len(refs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	rawSet := make([]string, 0, len(refs))
	lowerSet := make([]string, 0, len(refs))
	for _, raw := range refs {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		if !slices.Contains(rawSet, t) {
			rawSet = append(rawSet, t)
		}
		l := strings.ToLower(t)
		if !slices.Contains(lowerSet, l) {
			lowerSet = append(lowerSet, l)
		}
	}
	if len(rawSet) == 0 {
		return out, nil
	}

	var docs []entryDoc
	if err := ds.Collection(entriesCollection).Find(
		ctx,
		datastore.Or(
			datastore.In("entryId", rawSet),
			datastore.In("slug", lowerSet),
		),
		datastore.FindOptions{},
		&docs,
	); err != nil {
		return nil, err
	}

	byID := make(map[string]api.Entry, len(docs))
	bySlug := make(map[string]api.Entry, len(docs))
	for _, doc := range docs {
		entry := fromEntryDoc(doc)
		byID[entry.EntryID] = entry
		bySlug[entry.Slug] = entry
	}
	for _, ref := range refs {
		t := strings.TrimSpace(ref)
		if t == "" {
			continue
		}
		if e, ok := byID[t]; ok {
			out[ref] = e
			continue
		}
		if e, ok := bySlug[strings.ToLower(t)]; ok {
			out[ref] = e
		}
	}
	return out, nil
}

// ListEntries returns paginated published wiki entries filtered by query, category, tags, and lock state.
func (s *WikiStore) ListEntries(ctx context.Context, q api.ListEntriesQuery) ([]api.Entry, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("status", api.StatusPublished)}
	if cat := strings.ToLower(strings.TrimSpace(q.Category)); cat != "" {
		clauses = append(clauses, datastore.Eq("category", cat))
	}
	if len(q.TagIDs) > 0 {
		clauses = append(clauses, datastore.In("tagIds", q.TagIDs))
	}
	if q.Locked != nil {
		clauses = append(clauses, datastore.Eq("locked", *q.Locked))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("slug", kw, true),
			datastore.Contains("aliases", kw, true),
			datastore.Contains("summary", kw, true),
		))
	}
	filter := datastore.And(clauses...)

	col := ds.Collection(entriesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Entry{}, 0, nil
	}

	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	skip := int64((page - 1) * pageSize)

	var docs []entryDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("entryId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}

	out := make([]api.Entry, 0, len(docs))
	for _, doc := range docs {
		out = append(out, fromEntryDoc(doc))
	}
	return out, total, nil
}

// CreateProposal records a pending collaborator edit proposal after enforcing per-user pending limits.
func (s *WikiStore) CreateProposal(ctx context.Context, in api.CreateProposalInput) (api.Proposal, error) {
	ds, err := s.store()
	if err != nil {
		return api.Proposal{}, err
	}
	now := s.nowMillis(in.Now)
	proposalID, err := s.newUUID(now)
	if err != nil {
		return api.Proposal{}, err
	}

	prop := api.Proposal{
		ProposalID:           proposalID,
		EntryID:              in.EntryID,
		BaseRevision:         in.BaseRevision,
		ProposerAccountID:    in.ProposerAccountID,
		ProposerUID:          in.ProposerUID,
		ProposedTitle:        in.ProposedTitle,
		ProposedSummary:      in.ProposedSummary,
		ProposedAliases:      slices.Clone(in.ProposedAliases),
		ProposedBodyMarkdown: in.ProposedBodyMarkdown,
		ProposedTagIDs:       slices.Clone(in.ProposedTagIDs),
		ChangeSummary:        in.ChangeSummary,
		Status:               api.ProposalStatusPending,
		CreatedAt:            now,
	}
	normalizeProposalSlices(&prop)

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		if in.MaxPendingPerUser > 0 {
			pendingCount, countErr := ds.Collection(proposalsCollection).Count(txCtx, datastore.And(
				datastore.Eq("proposerAccountId", in.ProposerAccountID),
				datastore.Eq("status", api.ProposalStatusPending),
			))
			if countErr != nil {
				return countErr
			}
			if pendingCount >= int64(in.MaxPendingPerUser) {
				return api.ErrTooManyPendingProposals
			}
		}
		return ds.Collection(proposalsCollection).InsertOne(txCtx, toProposalDoc(prop))
	})
	if err != nil {
		return api.Proposal{}, err
	}
	return prop, nil
}

// GetProposal fetches one edit proposal by proposalId.
func (s *WikiStore) GetProposal(ctx context.Context, proposalID string) (api.Proposal, error) {
	ds, err := s.store()
	if err != nil {
		return api.Proposal{}, err
	}
	var doc proposalDoc
	if err := ds.Collection(proposalsCollection).FindOne(ctx, datastore.Eq("proposalId", strings.TrimSpace(proposalID)), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Proposal{}, api.ErrProposalNotFound
		}
		return api.Proposal{}, err
	}
	return fromProposalDoc(doc), nil
}

// ListProposals returns paginated proposals for an entry filtered by optional status.
func (s *WikiStore) ListProposals(ctx context.Context, entryID, status string, page, pageSize int) ([]api.Proposal, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("entryId", entryID)}
	if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(proposalsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Proposal{}, 0, nil
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	skip := int64((page - 1) * pageSize)

	var docs []proposalDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("proposalId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}

	out := make([]api.Proposal, 0, len(docs))
	for _, doc := range docs {
		out = append(out, fromProposalDoc(doc))
	}
	return out, total, nil
}

// WithdrawProposal lets the original proposer withdraw a still-pending proposal.
func (s *WikiStore) WithdrawProposal(ctx context.Context, proposalID, actorAccountID string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	col := ds.Collection(proposalsCollection)
	var doc proposalDoc
	if err := col.FindOne(ctx, datastore.Eq("proposalId", strings.TrimSpace(proposalID)), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrProposalNotFound
		}
		return err
	}
	if doc.ProposerAccountID != actorAccountID {
		return api.ErrForbidden
	}
	if doc.Status != api.ProposalStatusPending {
		return api.ErrProposalNotPending
	}
	res, err := col.UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("proposalId", doc.ProposalID),
			datastore.Eq("status", api.ProposalStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.ProposalStatusWithdrawn).
			Set("reviewedAt", now),
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched == 0 {
		return api.ErrProposalNotPending
	}
	return nil
}

// ApproveProposal atomically validates optimistic revision concurrency, updates the live entry,
// appends an immutable revision snapshot, marks the proposal approved, and invalidates glossary L1 cache.
func (s *WikiStore) ApproveProposal(ctx context.Context, in api.ApproveProposalInput) (api.Proposal, api.Entry, api.Revision, error) {
	ds, err := s.store()
	if err != nil {
		return api.Proposal{}, api.Entry{}, api.Revision{}, err
	}
	now := s.nowMillis(in.Now)
	trimmedProposalID := strings.TrimSpace(in.ProposalID)

	// Pre-flight check outside the transaction so asset ownership attachment happens
	// strictly outside WithinTx without crossing domain transaction boundaries.
	var preProp proposalDoc
	if err := ds.Collection(proposalsCollection).FindOne(ctx, datastore.Eq("proposalId", trimmedProposalID), datastore.FindOneOptions{}, &preProp); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Proposal{}, api.Entry{}, api.Revision{}, api.ErrProposalNotFound
		}
		return api.Proposal{}, api.Entry{}, api.Revision{}, err
	}
	if preProp.Status != api.ProposalStatusPending {
		return api.Proposal{}, api.Entry{}, api.Revision{}, api.ErrProposalNotPending
	}

	var preEntry entryDoc
	if err := ds.Collection(entriesCollection).FindOne(ctx, datastore.Eq("entryId", preProp.EntryID), datastore.FindOneOptions{}, &preEntry); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Proposal{}, api.Entry{}, api.Revision{}, api.ErrNotFound
		}
		return api.Proposal{}, api.Entry{}, api.Revision{}, err
	}
	if preEntry.Status != api.StatusPublished {
		return api.Proposal{}, api.Entry{}, api.Revision{}, api.ErrNotFound
	}
	if !in.ForceMerge && preEntry.CurrentRevision != preProp.BaseRevision {
		return api.Proposal{}, api.Entry{}, api.Revision{}, api.ErrRevisionConflict
	}

	_, attachedImages, err := s.attachNewEntryAssets(
		ctx,
		preProp.ProposerAccountID,
		preEntry.EntryID,
		preEntry.CoverKey,
		preEntry.CoverKey,
		preEntry.ImageKeys,
		in.RenderedImageKeys,
	)
	if err != nil {
		return api.Proposal{}, api.Entry{}, api.Revision{}, err
	}

	var (
		oldEntry     api.Entry
		updatedEntry api.Entry
		updatedProp  api.Proposal
		newRev       api.Revision
	)

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var pDoc proposalDoc
		if err := ds.Collection(proposalsCollection).FindOne(txCtx, datastore.Eq("proposalId", trimmedProposalID), datastore.FindOneOptions{}, &pDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrProposalNotFound
			}
			return err
		}
		if pDoc.Status != api.ProposalStatusPending {
			return api.ErrProposalNotPending
		}

		var eDoc entryDoc
		if err := ds.Collection(entriesCollection).FindOne(txCtx, datastore.Eq("entryId", pDoc.EntryID), datastore.FindOneOptions{}, &eDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if eDoc.Status != api.StatusPublished {
			return api.ErrNotFound
		}
		if !in.ForceMerge && eDoc.CurrentRevision != pDoc.BaseRevision {
			return api.ErrRevisionConflict
		}

		oldEntry = fromEntryDoc(eDoc)
		prop := fromProposalDoc(pDoc)
		nextRevNum := oldEntry.CurrentRevision + 1

		updatedEntry = oldEntry
		updatedEntry.Title = prop.ProposedTitle
		updatedEntry.Summary = prop.ProposedSummary
		updatedEntry.Aliases = slices.Clone(prop.ProposedAliases)
		updatedEntry.BodyMarkdown = prop.ProposedBodyMarkdown
		updatedEntry.BodyHTML = in.RenderedBodyHTML
		updatedEntry.TOC = slices.Clone(in.RenderedTOC)
		updatedEntry.ImageKeys = slices.Clone(in.RenderedImageKeys)
		updatedEntry.TagIDs = slices.Clone(prop.ProposedTagIDs)
		updatedEntry.CurrentRevision = nextRevNum
		updatedEntry.LastEditorAccountID = prop.ProposerAccountID
		updatedEntry.LastEditorUID = prop.ProposerUID
		updatedEntry.UpdatedAt = now
		normalizeEntrySlices(&updatedEntry)

		updRes, err := ds.Collection(entriesCollection).UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("entryId", oldEntry.EntryID),
				datastore.Eq("currentRevision", oldEntry.CurrentRevision),
				datastore.Eq("status", api.StatusPublished),
			),
			datastore.NewMutation().
				Set("title", updatedEntry.Title).
				Set("summary", updatedEntry.Summary).
				Set("aliases", updatedEntry.Aliases).
				Set("bodyMarkdown", updatedEntry.BodyMarkdown).
				Set("bodyHtml", updatedEntry.BodyHTML).
				Set("toc", toTOCItemDocs(updatedEntry.TOC)).
				Set("imageKeys", updatedEntry.ImageKeys).
				Set("tagIds", updatedEntry.TagIDs).
				Set("currentRevision", updatedEntry.CurrentRevision).
				Set("lastEditorAccountId", updatedEntry.LastEditorAccountID).
				Set("lastEditorUid", updatedEntry.LastEditorUID).
				Set("updatedAt", updatedEntry.UpdatedAt),
			false,
		)
		if err != nil {
			return err
		}
		if updRes.Matched == 0 {
			return api.ErrRevisionConflict
		}

		newRev = api.Revision{
			EntryID:           oldEntry.EntryID,
			RevisionNumber:    nextRevNum,
			Title:             updatedEntry.Title,
			Summary:           updatedEntry.Summary,
			Aliases:           slices.Clone(updatedEntry.Aliases),
			BodyMarkdown:      updatedEntry.BodyMarkdown,
			BodyHTML:          updatedEntry.BodyHTML,
			TOC:               slices.Clone(updatedEntry.TOC),
			ImageKeys:         slices.Clone(updatedEntry.ImageKeys),
			TagIDs:            slices.Clone(updatedEntry.TagIDs),
			EditorAccountID:   prop.ProposerAccountID,
			EditorUID:         prop.ProposerUID,
			ReviewerAccountID: in.ReviewerAccountID,
			ProposalID:        prop.ProposalID,
			ChangeSummary:     prop.ChangeSummary,
			CreatedAt:         now,
		}
		normalizeRevisionSlices(&newRev)

		if err := ds.Collection(revisionsCollection).InsertOne(txCtx, toRevisionDoc(newRev)); err != nil {
			return err
		}

		propRes, err := ds.Collection(proposalsCollection).UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("proposalId", prop.ProposalID),
				datastore.Eq("status", api.ProposalStatusPending),
			),
			datastore.NewMutation().
				Set("status", api.ProposalStatusApproved).
				Set("reviewerAccountId", in.ReviewerAccountID).
				Set("reviewNote", in.ReviewNote).
				Set("mergedRevision", nextRevNum).
				Set("reviewedAt", now),
			false,
		)
		if err != nil {
			return err
		}
		if propRes.Matched == 0 {
			return api.ErrProposalNotPending
		}

		updatedProp = prop
		updatedProp.Status = api.ProposalStatusApproved
		updatedProp.ReviewerAccountID = in.ReviewerAccountID
		updatedProp.ReviewNote = in.ReviewNote
		updatedProp.MergedRevision = nextRevNum
		updatedProp.ReviewedAt = now

		return nil
	})
	if err != nil {
		s.rollbackAttachedEntryAssets(ctx, preProp.ProposerAccountID, preEntry.EntryID, false, attachedImages)
		return api.Proposal{}, api.Entry{}, api.Revision{}, err
	}

	s.invalidateGlossary(oldEntry, updatedEntry)
	if detachErr := s.detachRemovedEntryAssets(
		ctx,
		updatedProp.ProposerAccountID,
		oldEntry.EntryID,
		oldEntry.CoverKey,
		updatedEntry.CoverKey,
		oldEntry.ImageKeys,
		updatedEntry.ImageKeys,
	); detachErr != nil {
		return updatedProp, updatedEntry, newRev, detachErr
	}
	return updatedProp, updatedEntry, newRev, nil
}

// RejectProposal marks a pending proposal as rejected with an optional review note.
func (s *WikiStore) RejectProposal(ctx context.Context, in api.RejectProposalInput) (api.Proposal, error) {
	ds, err := s.store()
	if err != nil {
		return api.Proposal{}, err
	}
	now := s.nowMillis(in.Now)
	col := ds.Collection(proposalsCollection)

	var doc proposalDoc
	if err := col.FindOne(ctx, datastore.Eq("proposalId", strings.TrimSpace(in.ProposalID)), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Proposal{}, api.ErrProposalNotFound
		}
		return api.Proposal{}, err
	}
	if doc.Status != api.ProposalStatusPending {
		return api.Proposal{}, api.ErrProposalNotPending
	}
	res, err := col.UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("proposalId", doc.ProposalID),
			datastore.Eq("status", api.ProposalStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.ProposalStatusRejected).
			Set("reviewerAccountId", in.ReviewerAccountID).
			Set("reviewNote", in.ReviewNote).
			Set("reviewedAt", now),
		false,
	)
	if err != nil {
		return api.Proposal{}, err
	}
	if res.Matched == 0 {
		return api.Proposal{}, api.ErrProposalNotPending
	}

	out := fromProposalDoc(doc)
	out.Status = api.ProposalStatusRejected
	out.ReviewerAccountID = in.ReviewerAccountID
	out.ReviewNote = in.ReviewNote
	out.ReviewedAt = now
	return out, nil
}

// ListRevisions returns paginated immutable revisions for an entry ordered newest first.
func (s *WikiStore) ListRevisions(ctx context.Context, entryID string, page, pageSize int) ([]api.Revision, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("entryId", entryID)
	col := ds.Collection(revisionsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Revision{}, 0, nil
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	skip := int64((page - 1) * pageSize)

	var docs []revisionDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("revisionNumber")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}

	out := make([]api.Revision, 0, len(docs))
	for _, doc := range docs {
		out = append(out, fromRevisionDoc(doc))
	}
	return out, total, nil
}

// GetRevision fetches one immutable snapshot by (entryId, revisionNumber).
func (s *WikiStore) GetRevision(ctx context.Context, entryID string, revisionNumber int) (api.Revision, error) {
	ds, err := s.store()
	if err != nil {
		return api.Revision{}, err
	}
	var doc revisionDoc
	if err := ds.Collection(revisionsCollection).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("entryId", entryID),
			datastore.Eq("revisionNumber", revisionNumber),
		),
		datastore.FindOneOptions{},
		&doc,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Revision{}, api.ErrRevisionNotFound
		}
		return api.Revision{}, err
	}
	return fromRevisionDoc(doc), nil
}

// RollbackEntry restores an entry to targetRevision by appending a new revision N+1 atomically.
func (s *WikiStore) RollbackEntry(ctx context.Context, in api.RollbackEntryInput) (api.Entry, api.Revision, error) {
	ds, err := s.store()
	if err != nil {
		return api.Entry{}, api.Revision{}, err
	}
	now := s.nowMillis(in.Now)

	var (
		oldEntry     api.Entry
		updatedEntry api.Entry
		newRev       api.Revision
	)

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		eDoc, findErr := s.findEntryDocByRef(txCtx, ds, in.EntryRef)
		if findErr != nil {
			return findErr
		}
		if eDoc.Status != api.StatusPublished {
			return api.ErrNotFound
		}

		var targetDoc revisionDoc
		if err := ds.Collection(revisionsCollection).FindOne(
			txCtx,
			datastore.And(
				datastore.Eq("entryId", eDoc.EntryID),
				datastore.Eq("revisionNumber", in.TargetRevision),
			),
			datastore.FindOneOptions{},
			&targetDoc,
		); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrRevisionNotFound
			}
			return err
		}

		oldEntry = fromEntryDoc(eDoc)
		targetRev := fromRevisionDoc(targetDoc)
		nextRevNum := oldEntry.CurrentRevision + 1

		bodyHTML := targetRev.BodyHTML
		if in.RenderedBodyHTML != "" {
			bodyHTML = in.RenderedBodyHTML
		}
		toc := targetRev.TOC
		if len(in.RenderedTOC) > 0 || (len(toc) == 0 && in.RenderedTOC != nil) {
			toc = slices.Clone(in.RenderedTOC)
		}
		imgKeys := targetRev.ImageKeys
		if len(in.ImageKeys) > 0 || (len(imgKeys) == 0 && in.ImageKeys != nil) {
			imgKeys = slices.Clone(in.ImageKeys)
		}

		updatedEntry = oldEntry
		updatedEntry.Title = targetRev.Title
		updatedEntry.Summary = targetRev.Summary
		updatedEntry.Aliases = slices.Clone(targetRev.Aliases)
		updatedEntry.BodyMarkdown = targetRev.BodyMarkdown
		updatedEntry.BodyHTML = bodyHTML
		updatedEntry.TOC = slices.Clone(toc)
		updatedEntry.ImageKeys = slices.Clone(imgKeys)
		updatedEntry.TagIDs = slices.Clone(targetRev.TagIDs)
		updatedEntry.CurrentRevision = nextRevNum
		updatedEntry.LastEditorAccountID = in.ActorAccountID
		updatedEntry.LastEditorUID = in.ActorUID
		updatedEntry.UpdatedAt = now
		normalizeEntrySlices(&updatedEntry)

		updRes, err := ds.Collection(entriesCollection).UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("entryId", oldEntry.EntryID),
				datastore.Eq("currentRevision", oldEntry.CurrentRevision),
				datastore.Eq("status", api.StatusPublished),
			),
			datastore.NewMutation().
				Set("title", updatedEntry.Title).
				Set("summary", updatedEntry.Summary).
				Set("aliases", updatedEntry.Aliases).
				Set("bodyMarkdown", updatedEntry.BodyMarkdown).
				Set("bodyHtml", updatedEntry.BodyHTML).
				Set("toc", toTOCItemDocs(updatedEntry.TOC)).
				Set("imageKeys", updatedEntry.ImageKeys).
				Set("tagIds", updatedEntry.TagIDs).
				Set("currentRevision", updatedEntry.CurrentRevision).
				Set("lastEditorAccountId", updatedEntry.LastEditorAccountID).
				Set("lastEditorUid", updatedEntry.LastEditorUID).
				Set("updatedAt", updatedEntry.UpdatedAt),
			false,
		)
		if err != nil {
			return err
		}
		if updRes.Matched == 0 {
			return api.ErrRevisionConflict
		}

		newRev = api.Revision{
			EntryID:              oldEntry.EntryID,
			RevisionNumber:       nextRevNum,
			Title:                updatedEntry.Title,
			Summary:              updatedEntry.Summary,
			Aliases:              slices.Clone(updatedEntry.Aliases),
			BodyMarkdown:         updatedEntry.BodyMarkdown,
			BodyHTML:             updatedEntry.BodyHTML,
			TOC:                  slices.Clone(updatedEntry.TOC),
			ImageKeys:            slices.Clone(updatedEntry.ImageKeys),
			TagIDs:               slices.Clone(updatedEntry.TagIDs),
			EditorAccountID:      in.ActorAccountID,
			EditorUID:            in.ActorUID,
			ReviewerAccountID:    in.ActorAccountID,
			RollbackFromRevision: in.TargetRevision,
			ChangeSummary:        in.Reason,
			CreatedAt:            now,
		}
		normalizeRevisionSlices(&newRev)

		return ds.Collection(revisionsCollection).InsertOne(txCtx, toRevisionDoc(newRev))
	})
	if err != nil {
		return api.Entry{}, api.Revision{}, err
	}
	s.invalidateGlossary(oldEntry, updatedEntry)
	return updatedEntry, newRev, nil
}

// SetEntryLock updates the lock state of a wiki entry and invalidates glossary L1 cache.
func (s *WikiStore) SetEntryLock(ctx context.Context, in api.SetLockInput) (api.Entry, error) {
	ds, err := s.store()
	if err != nil {
		return api.Entry{}, err
	}
	now := s.nowMillis(in.Now)
	eDoc, err := s.findEntryDocByRef(ctx, ds, in.EntryRef)
	if err != nil {
		return api.Entry{}, err
	}
	if eDoc.Status != api.StatusPublished {
		return api.Entry{}, api.ErrNotFound
	}

	entry := fromEntryDoc(eDoc)
	entry.Locked = in.Locked
	entry.UpdatedAt = now
	if in.Locked {
		entry.LockReason = in.LockReason
		entry.LockedByAccountID = in.ActorAccountID
		entry.LockedAt = now
	} else {
		entry.LockReason = ""
		entry.LockedByAccountID = ""
		entry.LockedAt = 0
	}

	if _, err := ds.Collection(entriesCollection).UpdateOne(
		ctx,
		datastore.Eq("entryId", entry.EntryID),
		datastore.NewMutation().
			Set("locked", entry.Locked).
			Set("lockReason", entry.LockReason).
			Set("lockedByAccountId", entry.LockedByAccountID).
			Set("lockedAt", entry.LockedAt).
			Set("updatedAt", entry.UpdatedAt),
		false,
	); err != nil {
		return api.Entry{}, err
	}
	s.invalidateGlossary(entry)
	return entry, nil
}

// SetEntryStatus updates entry publication status ("published"|"removed") for moderation targets.
func (s *WikiStore) SetEntryStatus(ctx context.Context, entryRef, status string, now int64) (api.Entry, error) {
	ds, err := s.store()
	if err != nil {
		return api.Entry{}, err
	}
	now = s.nowMillis(now)
	eDoc, err := s.findEntryDocByRef(ctx, ds, entryRef)
	if err != nil {
		return api.Entry{}, err
	}
	entry := fromEntryDoc(eDoc)
	entry.Status = status
	entry.UpdatedAt = now
	if _, err := ds.Collection(entriesCollection).UpdateOne(
		ctx,
		datastore.Eq("entryId", entry.EntryID),
		datastore.NewMutation().
			Set("status", status).
			Set("updatedAt", now),
		false,
	); err != nil {
		return api.Entry{}, err
	}
	s.invalidateGlossary(entry)
	return entry, nil
}

// BatchGlossary implements wiki.glossary@1.0.0 and serves POST /api/v1/wiki/glossary/batch.
// Keys resolve by entryId, normalized slug, or normalized alias via bounded batch queries
// backed by hotcache namespace "wiki-glossary" with runtimecfg-driven TTL.
func (s *WikiStore) BatchGlossary(ctx context.Context, keys []string) (map[string]api.GlossaryCard, error) {
	out := make(map[string]api.GlossaryCard)
	if len(keys) == 0 {
		return out, nil
	}

	cfg := config.Load(ctx, s.RuntimeCfg)
	ttl := time.Duration(cfg.GlossaryCacheTTLSeconds) * time.Second
	negTTL := ttl
	if negTTL > glossaryNegativeMaxTTL {
		negTTL = glossaryNegativeMaxTTL
	}
	batchLimit := cfg.GlossaryBatchMaxSize
	if batchLimit <= 0 {
		batchLimit = config.DefaultGlossaryBatchMaxSize
	}

	normToRaw := make(map[string][]string, len(keys))
	uniqueNorm := make([]string, 0, len(keys))
	for _, raw := range keys {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		norm := strings.ToLower(trimmed)
		if _, exists := normToRaw[norm]; !exists {
			uniqueNorm = append(uniqueNorm, norm)
		}
		if !slices.Contains(normToRaw[norm], trimmed) {
			normToRaw[norm] = append(normToRaw[norm], trimmed)
		}
	}
	if len(uniqueNorm) == 0 {
		return out, nil
	}

	misses := make([]string, 0, len(uniqueNorm))
	for _, norm := range uniqueNorm {
		if s.glossaryCache != nil {
			if rawVal, ok := s.glossaryCache.Get(ctx, norm); ok {
				if cached, valid := rawVal.(cachedGlossary); valid {
					if cached.found {
						for _, reqKey := range normToRaw[norm] {
							out[reqKey] = cloneGlossaryCard(cached.card)
						}
					}
					continue
				}
			}
		}
		misses = append(misses, norm)
	}
	if len(misses) == 0 {
		return out, nil
	}

	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	col := ds.Collection(entriesCollection)
	projection := []string{"entryId", "slug", "title", "summary", "aliases", "locked"}

	for start := 0; start < len(misses); start += batchLimit {
		end := start + batchLimit
		if end > len(misses) {
			end = len(misses)
		}
		chunk := misses[start:end]

		// Include original-case raw keys alongside lowercased keys for entryId queries.
		idKeys := make([]string, 0, len(chunk))
		for _, norm := range chunk {
			idKeys = append(idKeys, norm)
			for _, raw := range normToRaw[norm] {
				if raw != norm && !slices.Contains(idKeys, raw) {
					idKeys = append(idKeys, raw)
				}
			}
		}

		var rows []glossaryProjectionDoc
		if err := col.Find(
			ctx,
			datastore.And(
				datastore.Eq("status", api.StatusPublished),
				datastore.Or(
					datastore.In("entryId", idKeys),
					datastore.In("slug", chunk),
					datastore.In("aliases", chunk),
				),
			),
			datastore.FindOptions{Projection: projection},
			&rows,
		); err != nil {
			return nil, err
		}

		// Sort rows deterministically by entryId so alias precedence is reproducible.
		slices.SortFunc(rows, func(a, b glossaryProjectionDoc) int {
			return strings.Compare(a.EntryID, b.EntryID)
		})

		byID := make(map[string]api.GlossaryCard, len(rows))
		bySlug := make(map[string]api.GlossaryCard, len(rows))
		byAlias := make(map[string]api.GlossaryCard, len(rows))
		for _, row := range rows {
			card := entryToGlossaryCard(row.EntryID, row.Slug, row.Title, row.Summary, row.Aliases, row.Locked)
			byID[strings.ToLower(row.EntryID)] = card
			bySlug[strings.ToLower(row.Slug)] = card
			for _, a := range row.Aliases {
				na := strings.ToLower(strings.TrimSpace(a))
				if na != "" {
					if _, exists := byAlias[na]; !exists {
						byAlias[na] = card
					}
				}
			}
		}

		for _, norm := range chunk {
			var (
				card  api.GlossaryCard
				found bool
			)
			if c, ok := byID[norm]; ok {
				card, found = c, true
			} else if c, ok := bySlug[norm]; ok {
				card, found = c, true
			} else if c, ok := byAlias[norm]; ok {
				card, found = c, true
			}

			if s.glossaryCache != nil {
				entryTTL := ttl
				if !found {
					entryTTL = negTTL
				}
				s.glossaryCache.Set(ctx, norm, hotcache.Entry{
					Value: cachedGlossary{found: found, card: card},
					TTL:   entryTTL,
				})
			}
			if found {
				for _, reqKey := range normToRaw[norm] {
					out[reqKey] = cloneGlossaryCard(card)
				}
			}
		}
	}

	return out, nil
}

// SearchLocalEntries executes domain-native fallback search for search.sources@1.
func (s *WikiStore) SearchLocalEntries(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	clauses := []datastore.Filter{datastore.Eq("status", api.StatusPublished)}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("slug", kw, true),
			datastore.Contains("aliases", kw, true),
			datastore.Contains("summary", kw, true),
		))
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		clauses = append(clauses, datastore.Eq("creatorUid", *q.AuthorUID))
	}
	if part := strings.ToLower(strings.TrimSpace(q.Partition)); part != "" {
		clauses = append(clauses, datastore.Eq("category", part))
	}
	if q.PublishedFrom != nil {
		clauses = append(clauses, datastore.Gte("createdAt", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		clauses = append(clauses, datastore.Lte("createdAt", *q.PublishedTo))
	}

	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	var docs []entryDoc
	if err := ds.Collection(entriesCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("entryId")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
		return nil, err
	}

	items := make([]content.SearchItem, 0, len(docs))
	for _, doc := range docs {
		items = append(items, content.SearchItem{
			Kind:            "entry",
			ID:              doc.EntryID,
			ShortCode:       doc.Slug,
			Title:           doc.Title,
			Snippet:         doc.Summary,
			CoverURL:        doc.CoverKey,
			AuthorAccountID: doc.CreatorAccountID,
			AuthorUID:       doc.CreatorUID,
			Partition:       doc.Category,
			PublishedAt:     doc.CreatedAt,
			Score:           float64(doc.CurrentRevision),
		})
	}
	return items, nil
}

// ListEntriesByTagIDs serves tags.content-sources@1 aggregation feeds.
func (s *WikiStore) ListEntriesByTagIDs(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
	if len(q.TagIDs) == 0 {
		return []content.TagWorkItem{}, false, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}

	clauses := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.In("tagIds", q.TagIDs),
	}
	if len(q.BlockedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTagIDs))
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("creatorAccountId", q.BlockedAuthors))
	}
	if q.HasCursor {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("updatedAt", q.BeforeTime),
			datastore.And(
				datastore.Eq("updatedAt", q.BeforeTime),
				datastore.Lt("entryId", q.BeforeID),
			),
		))
	}

	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	sortSpecs := []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("entryId")}
	if q.Sort == "hot" {
		sortSpecs = []datastore.SortField{datastore.Desc("currentRevision"), datastore.Desc("updatedAt"), datastore.Desc("entryId")}
	}

	var docs []entryDoc
	if err := ds.Collection(entriesCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  sortSpecs,
			Limit: int64(limit + 1),
		},
		&docs,
	); err != nil {
		return nil, false, err
	}

	items := make([]content.TagWorkItem, 0, len(docs))
	for _, doc := range docs {
		items = append(items, content.TagWorkItem{
			Kind:            "entry",
			ID:              doc.EntryID,
			ShortCode:       doc.Slug,
			Title:           doc.Title,
			Summary:         doc.Summary,
			CoverURL:        doc.CoverKey,
			AuthorAccountID: doc.CreatorAccountID,
			AuthorUID:       doc.CreatorUID,
			TagIDs:          slices.Clone(doc.TagIDs),
			Popularity:      int64(doc.CurrentRevision),
			PublishedAt:     doc.CreatedAt,
		})
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

// CountEntriesByTagIDs counts published wiki entries matching any of tagIDs.
func (s *WikiStore) CountEntriesByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	if len(tagIDs) == 0 {
		return 0, nil
	}
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	return ds.Collection(entriesCollection).Count(ctx, datastore.And(
		datastore.Eq("status", api.StatusPublished),
		datastore.In("tagIds", tagIDs),
	))
}

// ExportAccountData gathers entries created, proposals submitted, and revisions authored by accountID.
func (s *WikiStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.store()
	if err != nil {
		return api.ExportBundle{}, err
	}
	bundle := api.ExportBundle{
		CreatedEntries: []api.Entry{},
		Proposals:      []api.Proposal{},
		Revisions:      []api.Revision{},
	}

	var eDocs []entryDoc
	if err := ds.Collection(entriesCollection).Find(
		ctx,
		datastore.Eq("creatorAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&eDocs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range eDocs {
		bundle.CreatedEntries = append(bundle.CreatedEntries, fromEntryDoc(doc))
	}

	var pDocs []proposalDoc
	if err := ds.Collection(proposalsCollection).Find(
		ctx,
		datastore.Eq("proposerAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&pDocs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range pDocs {
		bundle.Proposals = append(bundle.Proposals, fromProposalDoc(doc))
	}

	var rDocs []revisionDoc
	if err := ds.Collection(revisionsCollection).Find(
		ctx,
		datastore.Eq("editorAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&rDocs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range rDocs {
		bundle.Revisions = append(bundle.Revisions, fromRevisionDoc(doc))
	}

	return bundle, nil
}

// CleanupAccountData withdraws any pending edit proposals owned by an anonymized account
// while preserving community-published wiki entries and append-only revision integrity.
func (s *WikiStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	now := s.nowMillis(0)
	_, err = ds.Collection(proposalsCollection).UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("proposerAccountId", accountID),
			datastore.Eq("status", api.ProposalStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.ProposalStatusWithdrawn).
			Set("reviewedAt", now),
	)
	return err
}

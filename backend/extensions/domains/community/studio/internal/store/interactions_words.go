package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func (s *StudioStore) UpsertInteractionItem(ctx context.Context, item api.InteractionItem) error {
	if strings.TrimSpace(item.AuthorAccountID) == "" || strings.TrimSpace(item.Body) == "" {
		return api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	now := s.nowMillis(item.UpdatedAt)
	itemID := strings.TrimSpace(item.ItemID)
	if itemID == "" {
		itemID, err = s.newID(now)
		if err != nil {
			return err
		}
	}
	createdAt := item.CreatedAt
	if createdAt <= 0 {
		createdAt = now
	}
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	if kind != api.InteractionKindComment && kind != api.InteractionKindDanmaku {
		return api.ErrInvalidInput
	}
	_, err = ds.Collection(colInteractionItems).UpdateOne(
		ctx,
		datastore.Eq("itemId", itemID),
		datastore.NewMutation().
			Set("itemId", itemID).
			Set("authorAccountId", strings.TrimSpace(item.AuthorAccountID)).
			Set("kind", kind).
			Set("workKind", strings.ToLower(strings.TrimSpace(item.WorkKind))).
			Set("workRef", strings.TrimSpace(item.WorkRef)).
			Set("workTitle", strings.TrimSpace(item.WorkTitle)).
			Set("senderAccountId", strings.TrimSpace(item.SenderAccountID)).
			Set("senderUid", item.SenderUID).
			Set("senderName", strings.TrimSpace(item.SenderName)).
			Set("body", item.Body).
			Set("unread", item.Unread).
			Set("pinned", item.Pinned).
			Set("approved", item.Approved).
			Set("deleted", item.Deleted).
			Set("createdAt", createdAt).
			Set("updatedAt", now),
		true,
	)
	return err
}

func (s *StudioStore) ListInteractions(ctx context.Context, q api.InteractionQuery) ([]api.InteractionItem, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	conds := []datastore.Filter{
		datastore.Eq("authorAccountId", strings.TrimSpace(q.AuthorAccountID)),
		datastore.Eq("deleted", false),
	}
	kind := strings.ToLower(strings.TrimSpace(q.Kind))
	if kind == api.InteractionKindComment || kind == api.InteractionKindDanmaku {
		conds = append(conds, datastore.Eq("kind", kind))
	}
	if q.UnreadOnly {
		conds = append(conds, datastore.Eq("unread", true))
	}
	if ref := strings.TrimSpace(q.WorkRef); ref != "" {
		conds = append(conds, datastore.Eq("workRef", ref))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("body", kw, true),
			datastore.Contains("workTitle", kw, true),
			datastore.Contains("senderName", kw, true),
		))
	}
	filter := datastore.And(conds...)
	col := ds.Collection(colInteractionItems)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.InteractionItem{}, 0, nil
	}
	var docs []interactionItemDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("pinned"), datastore.Desc("createdAt"), datastore.Desc("itemId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.InteractionItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIInteractionItem(d))
	}
	return out, total, nil
}

func (s *StudioStore) BatchModerateInteractions(ctx context.Context, authorAccountID string, itemIDs []string, action string, now int64) (int, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	ids := sanitizeStringSlice(itemIDs)
	if authorAccountID == "" || len(ids) == 0 {
		return 0, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	mut := datastore.NewMutation().Set("updatedAt", now)
	switch strings.ToLower(strings.TrimSpace(action)) {
	case api.InteractionActionMarkRead:
		mut = mut.Set("unread", false)
	case api.InteractionActionDelete:
		mut = mut.Set("deleted", true).Set("unread", false)
	case api.InteractionActionPin:
		mut = mut.Set("pinned", true).Set("unread", false)
	case api.InteractionActionApprove:
		mut = mut.Set("approved", true).Set("unread", false)
	default:
		return 0, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	res, err := ds.Collection(colInteractionItems).UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("authorAccountId", authorAccountID),
			datastore.In("itemId", ids),
		),
		mut,
	)
	if err != nil {
		return 0, err
	}
	return int(res.Modified), nil
}

// NormalizeBlockedWords trims, deduplicates case-insensitively, and filters empty blocked terms.
func NormalizeBlockedWords(words []string) []string {
	if len(words) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(words))
	out := make([]string, 0, len(words))
	for _, w := range words {
		trimmed := strings.TrimSpace(w)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if _, dup := seen[lower]; dup {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

// TextMatchesBlockedWords performs case-insensitive substring matching against normalized creator words.
func TextMatchesBlockedWords(text string, words []string) bool {
	if len(words) == 0 {
		return false
	}
	lowerText := strings.ToLower(text)
	if strings.TrimSpace(lowerText) == "" {
		return false
	}
	for _, w := range words {
		needle := strings.ToLower(strings.TrimSpace(w))
		if needle != "" && strings.Contains(lowerText, needle) {
			return true
		}
	}
	return false
}

func (s *StudioStore) GetBlockedWords(ctx context.Context, authorAccountID string) (api.BlockedWordsConfig, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	ds, err := s.store()
	if err != nil {
		return api.BlockedWordsConfig{}, err
	}
	var doc blockedWordsDoc
	err = ds.Collection(colBlockedWords).FindOne(ctx, datastore.Eq("authorAccountId", authorAccountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BlockedWordsConfig{
			AuthorAccountID: authorAccountID,
			Words:           []string{},
		}, nil
	}
	if err != nil {
		return api.BlockedWordsConfig{}, err
	}
	words := slices.Clone(doc.Words)
	if words == nil {
		words = []string{}
	}
	return api.BlockedWordsConfig{
		AuthorAccountID: doc.AuthorAccountID,
		Words:           words,
		UpdatedAt:       doc.UpdatedAt,
	}, nil
}

func (s *StudioStore) UpsertBlockedWords(ctx context.Context, authorAccountID string, words []string, now int64) (api.BlockedWordsConfig, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	if authorAccountID == "" {
		return api.BlockedWordsConfig{}, api.ErrInvalidInput
	}
	ds, err := s.store()
	if err != nil {
		return api.BlockedWordsConfig{}, err
	}
	norm := NormalizeBlockedWords(words)
	now = s.nowMillis(now)
	_, err = ds.Collection(colBlockedWords).UpdateOne(
		ctx,
		datastore.Eq("authorAccountId", authorAccountID),
		datastore.NewMutation().
			Set("authorAccountId", authorAccountID).
			Set("words", norm).
			Set("updatedAt", now),
		true,
	)
	if err != nil {
		return api.BlockedWordsConfig{}, err
	}
	if s.blockedWordsCache != nil {
		s.blockedWordsCache.Delete(authorAccountID)
	}
	return api.BlockedWordsConfig{
		AuthorAccountID: authorAccountID,
		Words:           norm,
		UpdatedAt:       now,
	}, nil
}

// MatchesCreatorBlock implements studio.creator-filter@1.0.0 with bounded L1 hotcache caching.
func (s *StudioStore) MatchesCreatorBlock(ctx context.Context, authorAccountID, text string) (bool, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	if authorAccountID == "" || strings.TrimSpace(text) == "" {
		return false, nil
	}
	load := func(loadCtx context.Context) ([]string, error) {
		cfg, err := s.GetBlockedWords(loadCtx, authorAccountID)
		if err != nil {
			return nil, err
		}
		return cfg.Words, nil
	}
	var words []string
	var err error
	if s.blockedWordsCache != nil {
		words, err = hotcache.GetOrLoad(ctx, s.blockedWordsCache, authorAccountID, load)
	} else {
		words, err = load(ctx)
	}
	if err != nil {
		return false, err
	}
	return TextMatchesBlockedWords(text, words), nil
}

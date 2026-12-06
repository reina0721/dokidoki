package store

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *StudioStore) UpsertInteractionItem(ctx context.Context, item api.InteractionItem) error {
	if strings.TrimSpace(item.AuthorAccountID) == "" || strings.TrimSpace(item.Body) == "" {
		return api.ErrInvalidInput
	}
	db, err := s.database()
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
	doc := interactionItemDoc{
		ItemID:          itemID,
		AuthorAccountID: strings.TrimSpace(item.AuthorAccountID),
		Kind:            kind,
		WorkKind:        strings.ToLower(strings.TrimSpace(item.WorkKind)),
		WorkRef:         strings.TrimSpace(item.WorkRef),
		WorkTitle:       strings.TrimSpace(item.WorkTitle),
		SenderAccountID: strings.TrimSpace(item.SenderAccountID),
		SenderUID:       item.SenderUID,
		SenderName:      strings.TrimSpace(item.SenderName),
		Body:            item.Body,
		Unread:          item.Unread,
		Pinned:          item.Pinned,
		Approved:        item.Approved,
		Deleted:         item.Deleted,
		CreatedAt:       createdAt,
		UpdatedAt:       now,
	}
	_, err = s.primaryCol(db, colInteractionItems).UpdateOne(
		ctx,
		bson.M{"itemId": itemID},
		bson.M{"$set": doc},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (s *StudioStore) ListInteractions(ctx context.Context, q api.InteractionQuery) ([]api.InteractionItem, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	filter := bson.M{
		"authorAccountId": strings.TrimSpace(q.AuthorAccountID),
		"deleted":         false,
	}
	kind := strings.ToLower(strings.TrimSpace(q.Kind))
	if kind == api.InteractionKindComment || kind == api.InteractionKindDanmaku {
		filter["kind"] = kind
	}
	if q.UnreadOnly {
		filter["unread"] = true
	}
	if ref := strings.TrimSpace(q.WorkRef); ref != "" {
		filter["workRef"] = ref
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		re := bson.Regex{Pattern: regexp.QuoteMeta(kw), Options: "i"}
		filter["$or"] = bson.A{
			bson.M{"body": re},
			bson.M{"workTitle": re},
			bson.M{"senderName": re},
		}
	}
	col := s.primaryCol(db, colInteractionItems)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.InteractionItem{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "pinned", Value: -1}, {Key: "createdAt", Value: -1}, {Key: "itemId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after reading interactions does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []interactionItemDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	set := bson.M{"updatedAt": now}
	switch strings.ToLower(strings.TrimSpace(action)) {
	case api.InteractionActionMarkRead:
		set["unread"] = false
	case api.InteractionActionDelete:
		set["deleted"] = true
		set["unread"] = false
	case api.InteractionActionPin:
		set["pinned"] = true
		set["unread"] = false
	case api.InteractionActionApprove:
		set["approved"] = true
		set["unread"] = false
	default:
		return 0, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	res, err := s.primaryCol(db, colInteractionItems).UpdateMany(
		ctx,
		bson.M{
			"authorAccountId": authorAccountID,
			"itemId":          bson.M{"$in": ids},
		},
		bson.M{"$set": set},
	)
	if err != nil {
		return 0, err
	}
	return int(res.ModifiedCount), nil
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
	db, err := s.database()
	if err != nil {
		return api.BlockedWordsConfig{}, err
	}
	var doc blockedWordsDoc
	err = s.primaryCol(db, colBlockedWords).FindOne(ctx, bson.M{"authorAccountId": authorAccountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.BlockedWordsConfig{}, err
	}
	norm := NormalizeBlockedWords(words)
	now = s.nowMillis(now)
	doc := blockedWordsDoc{
		AuthorAccountID: authorAccountID,
		Words:           norm,
		UpdatedAt:       now,
	}
	_, err = s.primaryCol(db, colBlockedWords).UpdateOne(
		ctx,
		bson.M{"authorAccountId": authorAccountID},
		bson.M{"$set": doc},
		options.UpdateOne().SetUpsert(true),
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

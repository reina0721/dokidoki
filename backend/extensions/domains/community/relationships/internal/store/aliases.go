package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const aliasBatchChunkSize = 500

type aliasDoc struct {
	OwnerAccountID  string `bson:"ownerAccountId"`
	TargetAccountID string `bson:"targetAccountId"`
	TargetUID       int64  `bson:"targetUid"`
	Alias           string `bson:"alias"`
	UpdatedAt       int64  `bson:"updatedAt"`
}

func (s *Store) aliasesWrite() (*mongo.Collection, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("relationship-aliases", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *Store) aliasesRead() (*mongo.Collection, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("relationship-aliases", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

// SetAlias creates or updates a viewer's private follow alias for a followed target user.
func (s *Store) SetAlias(ctx context.Context, actorAccountID string, targetUID int64, rawAlias string, now int64) (api.AliasEntry, error) {
	if actorAccountID == "" {
		return api.AliasEntry{}, api.ErrNotFollowing
	}
	alias, err := NormalizeAlias(rawAlias)
	if err != nil {
		return api.AliasEntry{}, err
	}
	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return api.AliasEntry{}, err
	}
	if target.AccountID == actorAccountID {
		return api.AliasEntry{}, api.ErrCannotFollowSelf
	}
	following, err := s.isFollowingPrimary(ctx, actorAccountID, target.AccountID)
	if err != nil {
		return api.AliasEntry{}, err
	}
	if !following {
		return api.AliasEntry{}, api.ErrNotFollowing
	}
	col, err := s.aliasesWrite()
	if err != nil {
		return api.AliasEntry{}, err
	}
	_, err = col.UpdateOne(
		ctx,
		bson.M{"ownerAccountId": actorAccountID, "targetAccountId": target.AccountID},
		bson.M{
			"$set": bson.M{
				"targetUid": target.UID,
				"alias":     alias,
				"updatedAt": now,
			},
			"$setOnInsert": bson.M{
				"ownerAccountId":  actorAccountID,
				"targetAccountId": target.AccountID,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return api.AliasEntry{}, err
	}
	s.invalidatePeerRec(actorAccountID)
	entry := api.AliasEntry{
		TargetAccountID: target.AccountID,
		TargetUID:       target.UID,
		Alias:           alias,
		UpdatedAt:       now,
	}
	if s.Profiles != nil {
		if cards, pErr := s.Profiles.BatchByAccountIDs(ctx, []string{target.AccountID}); pErr == nil {
			if c, ok := cards[target.AccountID]; ok {
				if c.UID > 0 {
					entry.TargetUID = c.UID
				}
				entry.Username = c.Username
				entry.Nickname = c.Nickname
				entry.Avatar = c.Avatar
				entry.Signature = c.Signature
			}
		}
	}
	return entry, nil
}

// DeleteAlias idempotently removes a viewer's private alias for targetUID.
func (s *Store) DeleteAlias(ctx context.Context, actorAccountID string, targetUID int64) error {
	if actorAccountID == "" {
		return nil
	}
	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return err
	}
	if target.AccountID == actorAccountID {
		return nil
	}
	if err := s.deleteAliasPair(ctx, actorAccountID, target.AccountID); err != nil {
		return err
	}
	s.invalidatePeerRec(actorAccountID)
	return nil
}

func (s *Store) deleteAliasPair(ctx context.Context, ownerAccountID, targetAccountID string) error {
	if ownerAccountID == "" || targetAccountID == "" {
		return nil
	}
	col, err := s.aliasesWrite()
	if err != nil {
		return err
	}
	_, err = col.DeleteOne(ctx, bson.M{"ownerAccountId": ownerAccountID, "targetAccountId": targetAccountID})
	return err
}

// ListAliases returns a paginated list of all private aliases owned by viewerAccountID.
func (s *Store) ListAliases(ctx context.Context, q api.AliasListQuery) ([]api.AliasEntry, int64, error) {
	if q.ViewerAccountID == "" {
		return []api.AliasEntry{}, 0, nil
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	col, err := s.aliasesRead()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"ownerAccountId": q.ViewerAccountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.AliasEntry{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "_id", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []aliasDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(docs))
	out := make([]api.AliasEntry, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.TargetAccountID)
		out = append(out, api.AliasEntry{
			TargetAccountID: d.TargetAccountID,
			TargetUID:       d.TargetUID,
			Alias:           d.Alias,
			UpdatedAt:       d.UpdatedAt,
		})
	}
	if s.Profiles != nil && len(ids) > 0 {
		if cards, pErr := s.Profiles.BatchByAccountIDs(ctx, ids); pErr == nil {
			for i := range out {
				if c, ok := cards[out[i].TargetAccountID]; ok {
					if c.UID > 0 {
						out[i].TargetUID = c.UID
					}
					out[i].Username = c.Username
					out[i].Nickname = c.Nickname
					out[i].Avatar = c.Avatar
					out[i].Signature = c.Signature
				}
			}
		}
	}
	return out, total, nil
}

// BatchAliases implements the narrow relationships.aliases@1 hydration port,
// returning viewer-specific aliases keyed by targetAccountID.
func (s *Store) BatchAliases(ctx context.Context, viewerAccountID string, targetAccountIDs []string) (map[string]string, error) {
	out := make(map[string]string)
	if viewerAccountID == "" || len(targetAccountIDs) == 0 {
		return out, nil
	}
	unique := make([]string, 0, len(targetAccountIDs))
	seen := make(map[string]struct{}, len(targetAccountIDs))
	for _, id := range targetAccountIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return out, nil
	}
	col, err := s.aliasesRead()
	if err != nil {
		return nil, err
	}
	proj := options.Find().SetProjection(bson.M{"_id": 0, "targetAccountId": 1, "alias": 1})
	for start := 0; start < len(unique); start += aliasBatchChunkSize {
		end := min(start+aliasBatchChunkSize, len(unique))
		chunk := unique[start:end]
		cur, err := col.Find(ctx, bson.M{
			"ownerAccountId":  viewerAccountID,
			"targetAccountId": bson.M{"$in": chunk},
		}, proj)
		if err != nil {
			return nil, err
		}
		for cur.Next(ctx) {
			var row struct {
				TargetAccountID string `bson:"targetAccountId"`
				Alias           string `bson:"alias"`
			}
			if err := cur.Decode(&row); err != nil {
				// Close cursor promptly before returning decode error; decode error takes precedence.
				_ = cur.Close(ctx)
				return nil, err
			}
			if row.TargetAccountID != "" && row.Alias != "" {
				out[row.TargetAccountID] = row.Alias
			}
		}
		if err := cur.Err(); err != nil {
			// Close cursor promptly before returning iteration error; iteration error takes precedence.
			_ = cur.Close(ctx)
			return nil, err
		}
		if err := cur.Close(ctx); err != nil {
			return nil, err
		}
	}
	return out, nil
}

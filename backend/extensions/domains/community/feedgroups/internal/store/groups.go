package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const DefaultMaxGroupMembers = 500

// Consumer-owned unnamed struct alias matching accounts.directory@1.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type AssetReferences interface {
	Attach(context.Context, string, string, string, string, string) error
	Detach(context.Context, string, string, string, string) error
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type FeedGroups struct {
	Database   docconn.Connection
	Tx         transaction.Transactor
	Accounts   AccountDirectory
	References AssetReferences
	Blocking   BlockRelations
	MaxMembers int
}

func (g *FeedGroups) maxMembers() int {
	if g.MaxMembers > 0 {
		return g.MaxMembers
	}
	return DefaultMaxGroupMembers
}

type groupDoc struct {
	GroupID       string   `bson:"feedGroupUuid"`
	OwnerID       string   `bson:"feedGroupCreatorUuid"`
	Name          string   `bson:"feedGroupName"`
	Cover         string   `bson:"customCover,omitempty"`
	MemberIDs     []string `bson:"uuidList"`
	PendingReview bool     `bson:"isUpdatedAfterReview,omitempty"`
	CreatedAt     int64    `bson:"createDateTime"`
	UpdatedAt     int64    `bson:"editDateTime"`
}

func toAPIGroup(d groupDoc) api.Group {
	members := d.MemberIDs
	if members == nil {
		members = []string{}
	}
	return api.Group{
		GroupID:       d.GroupID,
		OwnerID:       d.OwnerID,
		Name:          d.Name,
		Cover:         d.Cover,
		MemberIDs:     members,
		PendingReview: d.PendingReview,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

func (g *FeedGroups) collection() (*mongo.Collection, error) {
	db := docconn.Database(g.Database)
	if db == nil {
		return nil, errors.New("feedgroups database unavailable")
	}
	return db.Collection("feed-groups", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (g *FeedGroups) readCollection() (*mongo.Collection, error) {
	db := docconn.Database(g.Database)
	if db == nil {
		return nil, errors.New("feedgroups database unavailable")
	}
	return db.Collection("feed-groups", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (g *FeedGroups) GroupAuthors(ctx context.Context, owner, group string) ([]string, error) {
	col, err := g.readCollection()
	if err != nil {
		return nil, err
	}
	var row struct {
		Authors []string `bson:"uuidList"`
	}
	err = col.FindOne(ctx, bson.M{"feedGroupUuid": group, "feedGroupCreatorUuid": owner}, options.FindOne().SetProjection(bson.M{"uuidList": 1})).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, api.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.Authors == nil {
		return []string{}, nil
	}
	return row.Authors, nil
}

func (g *FeedGroups) IsMemberOfAny(ctx context.Context, ownerAccountID string, groupIDs []string, memberAccountID string) (bool, error) {
	if ownerAccountID == "" || memberAccountID == "" || len(groupIDs) == 0 {
		return false, nil
	}
	filtered := make([]string, 0, len(groupIDs))
	seen := make(map[string]struct{}, len(groupIDs))
	for _, id := range groupIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		filtered = append(filtered, id)
	}
	if len(filtered) == 0 {
		return false, nil
	}
	col, err := g.readCollection()
	if err != nil {
		return false, err
	}
	n, err := col.CountDocuments(ctx, bson.M{
		"feedGroupCreatorUuid": ownerAccountID,
		"feedGroupUuid":        bson.M{"$in": filtered},
		"uuidList":             memberAccountID,
	}, options.Count().SetLimit(1))
	return n > 0, err
}

func (g *FeedGroups) resolveMembers(ctx context.Context, ownerAccountID string, uids []int64) ([]string, error) {
	if len(uids) == 0 {
		return []string{}, nil
	}
	if g.Accounts == nil {
		return nil, errors.New("account directory unavailable")
	}
	found, err := g.Accounts.BatchByUIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	members := make([]string, 0, len(uids))
	seen := make(map[string]bool, len(uids))
	for _, uid := range uids {
		acc, ok := found[uid]
		if !ok || acc.AccountID == "" {
			return nil, api.ErrMembers
		}
		if g.Blocking != nil && ownerAccountID != "" && acc.AccountID != ownerAccountID {
			blocked, byOther, _, bErr := g.Blocking.BlockRelations(ctx, ownerAccountID, acc.AccountID, acc.UID)
			if bErr != nil {
				return nil, bErr
			}
			if blocked || byOther {
				return nil, api.ErrBlocked
			}
		}
		if !seen[acc.AccountID] {
			seen[acc.AccountID] = true
			members = append(members, acc.AccountID)
		}
	}
	if len(members) > g.maxMembers() {
		return nil, api.ErrCapacity
	}
	return members, nil
}

func (g *FeedGroups) withTx(ctx context.Context, fn func(context.Context) error) error {
	if g.Tx != nil {
		return g.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (g *FeedGroups) Create(ctx context.Context, in api.CreateInput) (api.Group, error) {
	members, err := g.resolveMembers(ctx, in.OwnerAccountID, in.MemberUIDs)
	if err != nil {
		return api.Group{}, err
	}
	id, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Group{}, err
	}
	col, err := g.collection()
	if err != nil {
		return api.Group{}, err
	}
	doc := groupDoc{
		GroupID:       id,
		OwnerID:       in.OwnerAccountID,
		Name:          in.Name,
		Cover:         in.Cover,
		MemberIDs:     members,
		PendingReview: true,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	err = g.withTx(ctx, func(tx context.Context) error {
		if _, err := col.InsertOne(tx, doc); err != nil {
			return err
		}
		if g.References != nil && in.Cover != "" {
			return g.References.Attach(tx, in.OwnerAccountID, "group-cover", "group/"+id, "cover", in.Cover)
		}
		return nil
	})
	if err != nil {
		return api.Group{}, err
	}
	return toAPIGroup(doc), nil
}

func (g *FeedGroups) List(ctx context.Context, q api.ListQuery) ([]api.Group, int64, error) {
	col, err := g.readCollection()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"feedGroupCreatorUuid": q.OwnerAccountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Group{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createDateTime", Value: -1}, {Key: "feedGroupUuid", Value: 1}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []groupDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Group, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIGroup(d))
	}
	return out, total, nil
}

func (g *FeedGroups) Update(ctx context.Context, in api.UpdateInput) (api.Group, error) {
	col, err := g.collection()
	if err != nil {
		return api.Group{}, err
	}
	var updated groupDoc
	err = g.withTx(ctx, func(tx context.Context) error {
		set := bson.M{"isUpdatedAfterReview": true, "editDateTime": in.Now}
		if in.Name != nil {
			set["feedGroupName"] = *in.Name
		}
		if in.Cover != nil {
			set["customCover"] = *in.Cover
		}
		e := col.FindOneAndUpdate(
			tx,
			bson.M{"feedGroupUuid": in.GroupID, "feedGroupCreatorUuid": in.OwnerAccountID},
			bson.M{"$set": set},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if errors.Is(e, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		if e != nil {
			return e
		}
		if g.References != nil && in.Cover != nil {
			return g.References.Attach(tx, in.OwnerAccountID, "group-cover", "group/"+in.GroupID, "cover", *in.Cover)
		}
		return nil
	})
	if err != nil {
		return api.Group{}, err
	}
	return toAPIGroup(updated), nil
}

func (g *FeedGroups) AddMembers(ctx context.Context, ownerAccountID, groupID string, uids []int64, now int64) (api.Group, error) {
	col, err := g.collection()
	if err != nil {
		return api.Group{}, err
	}
	var updated groupDoc
	err = g.withTx(ctx, func(tx context.Context) error {
		incoming, err := g.resolveMembers(tx, ownerAccountID, uids)
		if err != nil {
			return err
		}
		where := bson.M{"feedGroupUuid": groupID, "feedGroupCreatorUuid": ownerAccountID}
		var existing groupDoc
		if err := col.FindOne(tx, where).Decode(&existing); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		seen := make(map[string]bool, len(incoming)+len(existing.MemberIDs))
		merged := make([]string, 0, len(incoming)+len(existing.MemberIDs))
		for _, id := range incoming {
			if !seen[id] {
				seen[id] = true
				merged = append(merged, id)
			}
		}
		for _, id := range existing.MemberIDs {
			if !seen[id] {
				seen[id] = true
				merged = append(merged, id)
			}
		}
		if len(merged) > g.maxMembers() {
			return api.ErrCapacity
		}
		return col.FindOneAndUpdate(
			tx,
			where,
			bson.M{"$set": bson.M{"uuidList": merged, "editDateTime": now}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
	})
	if err != nil {
		return api.Group{}, err
	}
	return toAPIGroup(updated), nil
}

func (g *FeedGroups) RemoveMember(ctx context.Context, ownerAccountID, groupID string, uid int64, now int64) error {
	if g.Accounts == nil {
		return errors.New("account directory unavailable")
	}
	acc, found, err := g.Accounts.ByUID(ctx, uid)
	if err != nil {
		return err
	}
	if !found || acc.AccountID == "" {
		return api.ErrMembers
	}
	col, err := g.collection()
	if err != nil {
		return err
	}
	res, err := col.UpdateOne(
		ctx,
		bson.M{"feedGroupUuid": groupID, "feedGroupCreatorUuid": ownerAccountID},
		bson.M{"$pull": bson.M{"uuidList": acc.AccountID}, "$set": bson.M{"editDateTime": now}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (g *FeedGroups) DeleteOwned(ctx context.Context, ownerAccountID, groupID string) error {
	return g.deleteByFilter(ctx, bson.M{"feedGroupUuid": groupID, "feedGroupCreatorUuid": ownerAccountID}, groupID)
}

func (g *FeedGroups) AdminApprove(ctx context.Context, groupID string, now int64) error {
	col, err := g.collection()
	if err != nil {
		return err
	}
	res, err := col.UpdateOne(ctx, bson.M{"feedGroupUuid": groupID}, bson.M{"$set": bson.M{"isUpdatedAfterReview": false, "editDateTime": now}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (g *FeedGroups) AdminDelete(ctx context.Context, groupID string) error {
	return g.deleteByFilter(ctx, bson.M{"feedGroupUuid": groupID}, groupID)
}

func (g *FeedGroups) ListPending(ctx context.Context, page, pageSize int) ([]api.Group, int64, error) {
	col, err := g.collection()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"isUpdatedAfterReview": true}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Group{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createDateTime", Value: -1}, {Key: "feedGroupUuid", Value: 1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []groupDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Group, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIGroup(d))
	}
	return out, total, nil
}

func (g *FeedGroups) deleteByFilter(ctx context.Context, filter bson.M, groupID string) error {
	col, err := g.collection()
	if err != nil {
		return err
	}
	return g.withTx(ctx, func(tx context.Context) error {
		var deleted struct {
			Owner string `bson:"feedGroupCreatorUuid"`
		}
		err := col.FindOneAndDelete(tx, filter, options.FindOneAndDelete().SetProjection(bson.M{"feedGroupCreatorUuid": 1})).Decode(&deleted)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if g.References != nil && deleted.Owner != "" {
			return g.References.Detach(tx, deleted.Owner, "group-cover", "group/"+groupID, "cover")
		}
		return nil
	})
}

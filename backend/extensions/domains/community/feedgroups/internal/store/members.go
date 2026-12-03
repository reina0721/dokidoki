package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var ErrGroupMembers = api.ErrMembers
var ErrGroupCapacity = api.ErrCapacity

// resolveMembers performs one indexed query, then restores the requested order.
func (g *FeedGroups) resolveMembers(ctx context.Context, uids []float64) ([]string, error) {
	if len(uids) == 0 {
		return []string{}, nil
	}
	rows, err := g.Accounts.UIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	matches := make(map[int64]string, len(uids))
	for _, user := range rows {
		if matches[user.UID] != "" || user.UUID == "" {
			return nil, ErrGroupMembers
		}
		matches[user.UID] = user.UUID
	}
	members := make([]string, 0, len(uids))
	seen := make(map[string]bool)
	for _, uid := range uids {
		uuid := matches[int64(uid)]
		if uuid == "" {
			return nil, ErrGroupMembers
		}
		if !seen[uuid] {
			seen[uuid] = true
			members = append(members, uuid)
		}
	}
	return members, nil
}
func (g *FeedGroups) Members(ctx context.Context, owner, id string, uids []float64, remove bool) (bson.M, error) {
	var result bson.M
	err := g.Tx.Within(ctx, func(tx context.Context) error {
		incoming, err := g.resolveMembers(tx, uids)
		if err != nil {
			return err
		}
		where := bson.M{"feedGroupCreatorUuid": owner, "feedGroupUuid": id}
		var before struct {
			Members []string `bson:"uuidList"`
		}
		if err := g.collection().FindOne(tx, where, options.FindOne().SetProjection(bson.M{"uuidList": 1})).Decode(&before); err != nil {
			return err
		}
		// Add puts the incoming list first. Remove keeps the previous order.
		unique := make(map[string]bool, len(incoming)+len(before.Members))
		updated := make([]string, 0, len(incoming)+len(before.Members))
		for _, uuid := range incoming {
			unique[uuid] = true
			if !remove {
				updated = append(updated, uuid)
			}
		}
		for _, uuid := range before.Members {
			if !unique[uuid] {
				unique[uuid] = true
				updated = append(updated, uuid)
			}
		}
		if !remove && len(updated) > 10000 {
			return ErrGroupCapacity
		}
		return g.collection().FindOneAndUpdate(tx, where, bson.M{"$set": bson.M{"uuidList": updated, "editDateTime": clock.Now(g.Clock).UnixMilli()}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&result)
	})
	return result, err
}

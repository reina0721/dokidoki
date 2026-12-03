package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func lockRBACReferences(ctx context.Context, c *mongo.Collection, key string, values []string) error {
	if len(values) == 0 {
		return nil
	}
	names := bson.M{"$in": values}
	marker := "_rbacRef_" + bson.NewObjectID().Hex()
	filter := bson.M{key: names, marker: bson.M{"$exists": false}}
	matched, err := c.UpdateMany(ctx, filter, bson.M{"$set": bson.M{marker: true}})
	if err != nil {
		return err
	}
	if matched.MatchedCount != int64(len(values)) {
		return ErrRBACReference
	}
	_, err = c.UpdateMany(ctx, bson.M{key: names, marker: true}, bson.M{"$unset": bson.M{marker: ""}})
	return err
}

func (r *RBAC) SetUserRoles(ctx context.Context, user Subject, roles []string, now int64) error {
	if user.UUID == "" && user.UID == nil {
		return mongo.ErrNoDocuments
	}
	if user.UUID != "" {
		user.UID = nil
	}
	return r.Tx.Within(ctx, func(tx context.Context) error {
		if err := lockRBACReferences(tx, r.DB.Database().Collection(rbacRoles), "roleName", roles); err != nil {
			return err
		}
		return r.Grants.SetRoles(tx, user, roles, now)
	})
}

func (r *RBAC) UserRoles(ctx context.Context, uid int64) (RBACUserRoles, error) {
	var user RBACUserRoles
	var collection string
	var stages mongo.Pipeline
	var ok bool
	if r.Accounts != nil {
		collection, stages, ok = r.Accounts.RoleDetailsSource(uid)
	} else {
		collection, stages, ok = roleSource(Subject{UID: &uid}, bson.D{{Key: "UUID", Value: 1}, {Key: "uid", Value: 1}, {Key: "roles", Value: 1}})
	}
	if !ok {
		return user, mongo.ErrNoDocuments
	}
	stages = append(stages, bson.D{{Key: "$lookup", Value: bson.M{"from": rbacRoles, "localField": "roles", "foreignField": "roleName", "as": "userRole"}}})
	if r.Profiles != nil {
		stages = append(stages, r.Profiles.RBACInfoProjection()...)
	} else {
		stages = append(stages, bson.D{{Key: "$lookup", Value: bson.D{{Key: "from", Value: "user-infos"}, {Key: "localField", Value: "UUID"}, {Key: "foreignField", Value: "UUID"}, {Key: "as", Value: "userInfo"}}}}, bson.D{{Key: "$unwind", Value: "$userInfo"}})
	}
	stages = append(stages, bson.D{{Key: "$project", Value: bson.M{"uid": 1, "uuid": "$UUID", "roles": "$userRole", "username": "$userInfo.username", "userNickname": "$userInfo.userNickname", "avatar": "$userInfo.avatar"}}}, bson.D{{Key: "$limit", Value: 1}})
	cursor, err := readRoles(ctx, r.DB, collection, stages)
	if err != nil {
		return user, err
	}
	defer cursor.Close(ctx)
	if !cursor.Next(ctx) {
		if err := cursor.Err(); err != nil {
			return user, err
		}
		return user, mongo.ErrNoDocuments
	}
	err = cursor.Decode(&user)
	return user, err
}

package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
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
		return api.ErrRBACReference
	}
	_, err = c.UpdateMany(ctx, bson.M{key: names, marker: true}, bson.M{"$unset": bson.M{marker: ""}})
	return err
}

func (r *RBAC) SetUserRoles(ctx context.Context, uid int64, roles []string, now int64) error {
	if r.Accounts == nil {
		return errors.New("account directory unavailable")
	}
	summary, found, err := r.Accounts.ByUID(ctx, uid)
	if err != nil {
		return err
	}
	if !found {
		return api.ErrAbsent
	}
	// Verify referenced roles exist in rbac's own store before updating accounts' store
	// (no cross-extension shared database transaction).
	if len(roles) > 0 {
		col := docconn.Database(r.DB).Collection(rbacRoles, options.Collection().SetReadPreference(readpref.Primary()))
		count, err := col.CountDocuments(ctx, bson.M{"roleName": bson.M{"$in": roles}})
		if err != nil {
			return err
		}
		if count != int64(len(roles)) {
			return api.ErrRBACReference
		}
	}
	err = accountError(r.Grants.SetRoles(ctx, summary.AccountID, roles, now))
	if err == nil && r.Cache != nil {
		r.Cache.InvalidateAccount(summary.AccountID)
	}
	return err
}

func (r *RBAC) GetUserRoles(ctx context.Context, uid int64) (api.UserRolesRecord, error) {
	if r.Accounts == nil {
		return api.UserRolesRecord{}, errors.New("account directory unavailable")
	}
	summary, found, err := r.Accounts.ByUID(ctx, uid)
	if err != nil {
		return api.UserRolesRecord{}, err
	}
	if !found {
		return api.UserRolesRecord{}, api.ErrAbsent
	}
	out := api.UserRolesRecord{
		AccountID: summary.AccountID,
		UID:       summary.UID,
		Email:     summary.Email,
		RoleNames: summary.Roles,
		Roles:     []api.RoleRecord{},
	}
	if out.RoleNames == nil {
		out.RoleNames = []string{}
	}
	if len(summary.Roles) == 0 {
		return out, nil
	}
	col := docconn.Database(r.DB).Collection(rbacRoles, options.Collection().SetReadPreference(readpref.Primary()))
	cur, err := col.Find(ctx, bson.M{"roleName": bson.M{"$in": summary.Roles}})
	if err != nil {
		return api.UserRolesRecord{}, err
	}
	var docs []roleDoc
	if err := cur.All(ctx, &docs); err != nil {
		return api.UserRolesRecord{}, err
	}
	for _, d := range docs {
		out.Roles = append(out.Roles, toRoleRecord(d))
	}
	return out, nil
}

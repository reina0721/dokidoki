package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (r *RBAC) CreateRole(ctx context.Context, role RBACRole) (RBACRole, error) {
	result, err := dbconn.Database(r.DB).Collection(rbacRoles).InsertOne(ctx, role)
	if err == nil {
		role.ID = result.InsertedID
	}
	return role, err
}

func (r *RBAC) DeleteRole(ctx context.Context, name string) error {
	_, err := r.DeleteRoleMatched(ctx, name)
	return err
}

func (r *RBAC) DeleteRoleMatched(ctx context.Context, name string) (bool, error) {
	res, err := dbconn.Database(r.DB).Collection(rbacRoles).DeleteOne(ctx, bson.M{"roleName": name})
	return err == nil && res.DeletedCount > 0, err
}

func (r *RBAC) SetPermissions(ctx context.Context, name, actor string, paths []string, now int64) (RBACRole, error) {
	var role RBACRole
	err := r.Tx.Within(ctx, func(tx context.Context) error {
		if err := lockRBACReferences(tx, dbconn.Database(r.DB).Collection(rbacPaths), "apiPath", paths); err != nil {
			return err
		}
		update := bson.M{"$set": bson.M{"apiPathPermissions": paths, "lastEditorUuid": actor, "editDateTime": now}}
		return dbconn.Database(r.DB).Collection(rbacRoles).FindOneAndUpdate(tx, bson.M{"roleName": name}, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&role)
	})
	return role, err
}

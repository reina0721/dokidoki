package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (r *RBAC) CreatePath(ctx context.Context, path RBACPath) (RBACPath, error) {
	version := 0
	path.Version = &version
	_, err := dbconn.Database(r.DB).Collection(rbacPaths).InsertOne(ctx, path)
	path.Version = nil // Creation returns the public projection, while lists include stored metadata.
	return path, err
}

func (r *RBAC) DeletePath(ctx context.Context, path string) error {
	_, err := r.DeletePathMatched(ctx, path)
	return err
}

func (r *RBAC) DeletePathMatched(ctx context.Context, path string) (bool, error) {
	var matched bool
	err := r.Tx.Within(ctx, func(tx context.Context) error {
		res, err := dbconn.Database(r.DB).Collection(rbacPaths).DeleteOne(tx, bson.M{"apiPath": path})
		if err != nil {
			return err
		}
		matched = res.DeletedCount > 0
		err = dbconn.Database(r.DB).Collection(rbacRoles).FindOne(tx, bson.M{"apiPathPermissions": path}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil
		}
		if err != nil {
			return err
		}
		return ErrRBACAssigned // Roll back the deletion.
	})
	return err == nil && matched, err
}

package store

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func rbacSearchFilter(search RBACSearch, role bool) bson.M {
	filter := bson.M{}
	add := func(k string, v *string) {
		if v != nil && *v != "" {
			filter[k] = bson.Regex{Pattern: *v, Options: "i"}
		}
	}
	if role {
		add("roleName", &search.Role.Name)
		add("roleType", search.Role.Type)
		add("roleColor", search.Role.Color)
		add("roleDescription", search.Role.Description)
	} else {
		add("apiPath", &search.Path.Path)
		add("apiPathType", search.Path.Type)
		add("apiPathColor", search.Path.Color)
		add("apiPathDescription", search.Path.Description)
	}
	return filter
}

func listRBAC[T any](ctx context.Context, collection *mongo.Collection, search RBACSearch, roles bool, observer telemetry.Observer, join bson.M, decorate ...bson.M) (rows []T, total int64, resultErr error) {
	filter := rbacSearchFilter(search, roles)
	if observer != nil {
		start := time.Now()
		defer func() {
			telemetry.RecordWork(ctx, observer, "page", telemetry.PageWindow(search.Page, search.PageSize, 100), time.Since(start))
			if len(filter) > 0 {
				err := resultErr
				if err == mongo.ErrNoDocuments {
					err = nil
				}
				telemetry.RecordQueryWork(ctx, observer, start, err)
			}
		}()
	}
	count, err := collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if count == 0 {
		return nil, 0, mongo.ErrNoDocuments
	}
	// Keep each joined role as a separate BSON document even for large pages.
	page := bson.A{bson.M{"$match": filter}, bson.M{"$skip": (search.Page - 1) * search.PageSize}, bson.M{"$limit": search.PageSize}, bson.M{"$lookup": join}}
	for _, stage := range decorate {
		page = append(page, stage)
	}
	cursor, err := collection.Aggregate(ctx, page)
	if err != nil {
		return nil, 0, err
	}
	items := make([]T, 0)
	if err := cursor.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, count, nil
}

func (r *RBAC) ListPaths(ctx context.Context, search RBACSearch) ([]RBACPath, int64, error) {
	join := bson.M{"from": rbacRoles, "localField": "apiPath", "foreignField": "apiPathPermissions", "as": "assigned"}
	return listRBAC[RBACPath](ctx, dbconn.Database(r.DB).Collection(rbacPaths), search, false, r.Observer, join,
		bson.M{"$set": bson.M{"isAssignedOnce": bson.M{"$gt": bson.A{bson.M{"$size": "$assigned"}, 0}}}}, bson.M{"$unset": "assigned"})
}

func (r *RBAC) ListRoles(ctx context.Context, search RBACSearch) ([]RBACRole, int64, error) {
	join := bson.M{"from": rbacPaths, "localField": "apiPathPermissions", "foreignField": "apiPath", "as": "apiPathList"}
	return listRBAC[RBACRole](ctx, dbconn.Database(r.DB).Collection(rbacRoles), search, true, r.Observer, join)
}

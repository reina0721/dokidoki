package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Roles struct {
	DB       Database
	Accounts RoleSource
}

func (p Roles) LookupPath(ctx context.Context, actor Subject, path string) (bool, error) {
	var collection string
	var stages mongo.Pipeline
	var ok bool
	if p.Accounts != nil {
		collection, stages, ok = p.Accounts.RolePathSource(actor)
	} else {
		collection, stages, ok = roleSource(actor, bson.D{{Key: "roles", Value: 1}})
	}
	if !ok {
		return false, nil
	}
	stages = append(stages,
		bson.D{{Key: "$lookup", Value: bson.M{"from": rbacRoles, "localField": "roles", "foreignField": "roleName", "as": "rolesData"}}},
		bson.D{{Key: "$match", Value: bson.M{"rolesData.apiPathPermissions": path}}},
		bson.D{{Key: "$limit", Value: 1}},
		bson.D{{Key: "$project", Value: bson.M{"_id": 1}}},
	)
	c, err := readRoles(ctx, p.DB, collection, stages)
	if err != nil {
		return false, err
	}
	defer c.Close(ctx)
	return c.Next(ctx), c.Err()
}

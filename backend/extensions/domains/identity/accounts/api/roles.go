package api

import (
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// RoleSource supplies the account-owned prefix of the primary, simple-collation
// RBAC joins. Neither operation accepts query stages from a caller.
type RoleSource interface {
	RolePathSource(Subject) (string, mongo.Pipeline, bool)
	RoleDetailsSource(int64) (string, mongo.Pipeline, bool)
}

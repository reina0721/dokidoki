package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	rbacPaths = "rbac-api-lists"
	rbacRoles = "rbac-roles"
)

var (
	ErrRBACAssigned  = api.ErrRBACAssigned
	ErrRBACReference = api.ErrRBACReference
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Database interface{ Database() *mongo.Database }
type RoleSource interface {
	RolePathSource(Subject) (string, mongo.Pipeline, bool)
	RoleDetailsSource(int64) (string, mongo.Pipeline, bool)
}

func readRoles(ctx context.Context, db Database, collection string, stages mongo.Pipeline) (*mongo.Cursor, error) {
	source := db.Database().Collection(collection, options.Collection().SetReadPreference(readpref.Primary()))
	return source.Aggregate(ctx, stages, options.Aggregate().SetCollation(&options.Collation{Locale: "simple"}))
}

type RoleWriter interface {
	SetRoles(context.Context, Subject, []string, int64) error
}
type ProfileProjection interface{ RBACInfoProjection() mongo.Pipeline }
type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}
type RBAC struct {
	Observer telemetry.Observer
	DB       Database
	Tx       transaction.Transactor
	Accounts RoleSource
	Grants   RoleWriter
	Profiles ProfileProjection
}

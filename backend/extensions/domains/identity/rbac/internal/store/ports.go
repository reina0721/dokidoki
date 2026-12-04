package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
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
type Database = dbconn.Connection

func readRoles(ctx context.Context, db Database, collection string, stages mongo.Pipeline) (*mongo.Cursor, error) {
	source := dbconn.Database(db).Collection(collection, options.Collection().SetReadPreference(readpref.Primary()))
	return source.Aggregate(ctx, stages, options.Aggregate().SetCollation(&options.Collation{Locale: "simple"}))
}

type RoleWriter interface {
	SetRoles(context.Context, Subject, []string, int64) error
}
type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}
type RBAC struct {
	Observer telemetry.Observer
	DB       Database
	Tx       transaction.Transactor
	Grants   RoleWriter
}

package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Database interface{ Database() *mongo.Database }
type Targets interface {
	TargetUUID(context.Context, float64) (string, error)
}
type Locks interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}
type Profiles interface{ LookupByUUID(string, string) bson.M }
type Tags interface{ BlockTagLookup() bson.M }
type Adapters interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
}
type Blocks struct {
	Clock     clock.Source
	Admission admission.Policy
	Observer  telemetry.Observer
	DB        Database
	Tx        transaction.Transactor
	Accounts  Targets
	Locks     Locks
	Profiles  Profiles
	Tags      Tags
	Adapters  Adapters
}

// resolveTarget returns the UUID used in blocklists for both user actions.
func (s *Blocks) resolveTarget(ctx context.Context, owner string, m rules.BlockMutation) (string, error) {
	if m.Kind != rules.BlockUser && m.Kind != rules.BlockHide {
		return m.Value, nil
	}
	if m.TargetUID <= 0 {
		return "", rules.ErrBlockUserMissing
	}
	target, err := s.Accounts.TargetUUID(ctx, m.TargetUID)
	if fault.Is(err, mongo.ErrNoDocuments) || (err == nil && target == "") {
		return "", rules.ErrBlockUserMissing
	}
	if err == nil && target == owner {
		return "", rules.ErrBlockSelf
	}
	return target, err
}

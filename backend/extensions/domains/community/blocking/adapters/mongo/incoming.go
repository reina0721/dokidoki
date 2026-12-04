package mongo

import (
	"context"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
)

type IncomingSource interface{ IncomingBlockSourceV1() string }
type incomingSource struct{}

func (incomingSource) IncomingBlockSourceV1() string              { return "block_incoming_v1" }
func BindIncoming(db Database) (result IncomingSource, err error) { return incomingSource{}, nil }

type IncomingViews interface {
	EnsureStringReadProjection(context.Context, *driver.Database, string, string, string, string, ...string) error
}
type IncomingInputs struct {
	Setups  SetupSink
	Exports IncomingViews
}

func RegisterIncoming(in IncomingInputs) error {
	return in.Setups.AddSetup(Setup{ID: "blocking-incoming-v1", Order: 40, Suborder: 1, Ensure: func(ctx context.Context, db *driver.Database) error {
		return in.Exports.EnsureStringReadProjection(ctx, db, incomingSource{}.IncomingBlockSourceV1(), "blocklists", "type", "block", "operatorUUID", "value")
	}})
}

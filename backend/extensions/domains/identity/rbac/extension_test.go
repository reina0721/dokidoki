package rbac

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type sink struct{ got dbconn.Preparation }

func (s *sink) AddSetup(v dbconn.Preparation) error { s.got = v; return nil }

type indexProbe struct{}

func (indexProbe) EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error {
	panic("premature collection preparation")
}

type source struct{ selected bool }

func (s *source) RolePathSource(actor struct {
	UUID string
	UID  *int64
}) (string, mongo.Pipeline, bool) {
	s.selected = actor.UUID == "actor"
	return "actors", mongo.Pipeline{bson.D{{Key: "$project", Value: bson.M{"roles": 1}}}}, s.selected
}
func (*source) RoleDetailsSource(int64) (string, mongo.Pipeline, bool) {
	panic("unexpected role details read")
}

type database struct{ db *mongo.Database }

func (d database) Database() *mongo.Database { return d.db }
func TestSetupWaitsForMongoAndPathUsesSelectedSource(t *testing.T) {
	var s sink
	if err := RegisterSetup(SetupInputs{Setups: &s}); err != nil || s.got.ID != "rbac" || s.got.Order != 10 || s.got.Suborder != 0 || s.got.Ensure == nil {
		t.Fatal("wrong passive setup", err)
	}
	client, err := mongo.Connect()
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Disconnect(t.Context()); err != nil {
		t.Fatal(err)
	}
	accounts := &source{}
	p, err := RegisterPath(accounts, database{client.Database("permission_test")})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := p.AllowedPath(t.Context(), struct {
		UUID string
		UID  *int64
	}{UUID: "actor"}, "/x")
	if ok || !accounts.selected || !errors.Is(err, mongo.ErrClientDisconnected) {
		t.Fatal("wrong permission result", err)
	}
}

// The original embedding signature remains available to callers with default sources.
var _ func(transport.Routes, Ports) error = RegisterHTTP

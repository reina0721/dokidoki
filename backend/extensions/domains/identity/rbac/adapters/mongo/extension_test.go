package mongo

import (
	"context"
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type sink struct{ got Setup }

func (s *sink) AddSetup(v Setup) error { s.got = v; return nil }

type indexProbe struct{}

func (indexProbe) EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error {
	panic("premature collection preparation")
}

type source struct{ selected bool }

func (s *source) RoleMembershipSourceV1() string { s.selected = true; return "actors" }

type database struct{ db *mongo.Database }

func (d database) Database() *mongo.Database { return d.db }
func TestSetupWaitsForMongoAndPathUsesSelectedSource(t *testing.T) {
	var s sink
	if err := RegisterSetup(SetupInputs{Setups: &s, Indexes: indexProbe{}}); err != nil || s.got.ID != "rbac" || s.got.Order != 10 || s.got.Suborder != 0 || s.got.Ensure == nil {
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
	p, err := OpenPath(PermissionInputs{Accounts: accounts, Database: database{client.Database("permission_test")}})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := p.LookupPath(t.Context(), struct {
		UUID string
		UID  *int64
	}{UUID: "actor"}, "/x")
	if ok || !accounts.selected || !errors.Is(err, mongo.ErrClientDisconnected) {
		t.Fatal("wrong permission result", err)
	}
}

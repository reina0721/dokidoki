package rbac

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type sink struct{ got dbconn.Preparation }

func (s *sink) AddSetup(v dbconn.Preparation) error { s.got = v; return nil }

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
	paths, err := OpenPath(PermissionInputs{Database: mongoadapters.ForDatabase(client.Database("permission_test")).Connection()})
	if err != nil {
		t.Fatal(err)
	}
	selected := &observedPaths{EffectivePaths: paths}
	p, err := RegisterDecision(DecisionInputs{Paths: selected})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := p.AllowedPath(t.Context(), struct {
		UUID string
		UID  *int64
	}{UUID: "actor"}, "/x")
	if ok || !selected.called || !errors.Is(err, mongo.ErrClientDisconnected) {
		t.Fatal("wrong permission result", err)
	}
}

type observedPaths struct {
	EffectivePaths
	called bool
}

func (s *observedPaths) LookupPath(ctx context.Context, actor api.Subject, path string) (bool, error) {
	s.called = actor.UUID == "actor"
	return s.EffectivePaths.LookupPath(ctx, actor, path)
}

var _ func(RouteInputs) error = RegisterRoutes

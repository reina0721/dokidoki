package pathpermission

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func New(t *testing.T, db *mongo.Database) api.Permission {
	t.Helper()
	paths, err := rbac.OpenPath(rbac.PermissionInputs{Database: mongoadapters.ForDatabase(db).Connection()})
	if err != nil {
		t.Fatal(err)
	}
	v, err := rbac.RegisterDecision(rbac.DecisionInputs{Paths: paths})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

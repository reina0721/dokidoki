package pathpermission

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type database struct{ db *mongo.Database }

func (s database) Database() *mongo.Database { return s.db }

func New(t *testing.T, subjects rbac.RoleSource, db *mongo.Database) api.Permission {
	t.Helper()
	v, err := rbac.RegisterPath(subjects, database{db})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

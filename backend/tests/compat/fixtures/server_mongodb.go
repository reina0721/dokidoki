//go:build mongodb

package fixtures

import (
	"os"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// StartZeroConfigFull boots serverfull (with the MongoDB driver enabled) on
// isolated embedded SQLite files so live cross-engine MongoDB migration tests
// can dynamically switch stores onto MongoDB.
func StartZeroConfigFull(t testing.TB, environment string, integration map[string]string) *Server {
	t.Helper()
	server, stop := openCatalog(t, serverfull.Catalog(), environment, "", "", integration)
	t.Cleanup(stop)
	return server
}

// Start uses the caller's disposable MongoDB database. Cleanup drains the listener
// before the caller's database cleanup runs.
func Start(t *testing.T, environment string, db *mongo.Database) *Server {
	t.Helper()
	return StartWithConfig(t, environment, db, nil)
}

// StartWithConfig binds integration settings for caller-owned test providers.
func StartWithConfig(t testing.TB, environment string, db *mongo.Database, integration map[string]string) *Server {
	t.Helper()
	server, stop := Open(t, environment, db, integration)
	t.Cleanup(stop)
	return server
}

// Open starts a full release against MongoDB. The caller must stop it before releasing its database.
func Open(t testing.TB, environment string, db *mongo.Database, integration map[string]string) (*Server, func()) {
	t.Helper()
	return OpenWithURI(t, environment, db, os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), integration)
}

// OpenWithURI binds the same generated profile to a caller-owned, privately
// authenticated replica without placing its credentials in the process environment.
func OpenWithURI(t testing.TB, environment string, db *mongo.Database, uri string, integration map[string]string) (*Server, func()) {
	t.Helper()
	if uri == "" {
		t.Fatal("missing replica fixture")
	}
	return openCatalog(t, serverfull.Catalog(), environment, uri, db.Name(), integration)
}

package docconn_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"sync/atomic"
	"testing"
)

func TestConnectionHonorsPublicationAndRejectsForeignWrappers(t *testing.T) {
	var source atomic.Pointer[mongo.Database]
	conn := docconn.New(source.Load)
	if docconn.Database(conn) != nil || docconn.Database(nil) != nil {
		t.Fatal("inactive publication returned a database")
	}
	db := new(mongo.Database)
	source.Store(db)
	if docconn.Database(conn) != db {
		t.Fatal("publication changed identity")
	}
	type foreign struct{ docconn.Connection }
	if docconn.Database(foreign{conn}) != nil {
		t.Fatal("foreign wrapper acquired a database")
	}
	source.Store(nil)
	if docconn.Database(conn) != nil {
		t.Fatal("release retained a database")
	}
}

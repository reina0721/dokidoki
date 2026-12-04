package mongostore

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type database struct{ db *mongo.Database }

func (d database) Database() *mongo.Database { return d.db }

func TestMongoAuditDestinationLineage(t *testing.T) {
	rs := mongotest.StartAuthReplica(t)
	const business = "accounts_fixture"
	const name = "audit_fixture"
	access := rs.AuditAccess(t, business, name)
	cfg := Settings{Database: name, Reader: access.ReaderUser, Role: access.ReaderRole, Days: 30}
	d := Destination{Config: cfg, DB: database{access.Writer.Database(business)}}
	first, err := d.Prepare(rs.Context)
	if err != nil {
		t.Fatal(err)
	}
	admin := rs.Admin.Database(name)
	run(t, rs.Context, admin, bson.D{{Key: "updateUser", Value: access.ReaderUser}, {Key: "pwd", Value: rand.Text()}})
	rotated, err := d.Prepare(rs.Context)
	if err != nil || first != rotated || first.Legacy != name || first.Physical == "" {
		t.Fatal("credential rotation changed destination identity", err)
	}
	run(t, rs.Context, admin, bson.D{{Key: "dropUser", Value: access.ReaderUser}})
	run(t, rs.Context, admin, bson.D{{Key: "createUser", Value: access.ReaderUser}, {Key: "pwd", Value: rand.Text()}, {Key: "roles", Value: bson.A{access.ReaderRole}}})
	recreated, err := d.Prepare(rs.Context)
	if err != nil || recreated.Physical == first.Physical {
		t.Fatal("recreated account retained the former physical destination", err)
	}
}

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestLegacyAuditConfigErrorOrder(t *testing.T) {
	location := filepath.Join(t.TempDir(), "journal")
	cfg := section{"AUDIT_JOURNAL_CAPACITY": "0"}
	for _, tc := range []struct{ field, value string }{{"AUDIT_DATABASE", "facts"}, {"AUDIT_READER_USER", "reader"}, {"AUDIT_READER_ROLE", "role"}, {"AUDIT_JOURNAL_PATH", location}, {"AUDIT_RETENTION_DAYS", "31"}, {"AUDIT_JOURNAL_CAPACITY", "2"}} {
		_, err := Parse(t.Context(), cfg)
		var field *config.FieldError
		if !errors.As(err, &field) || field.Field != tc.field {
			t.Fatalf("expected field %s, got %v", tc.field, err)
		}
		cfg[tc.field] = tc.value
	}
	got, err := Parse(t.Context(), cfg)
	if err != nil || got.Days != 31 || got.Database != "facts" || got.Logical != "" {
		t.Fatal(got, err)
	}
}

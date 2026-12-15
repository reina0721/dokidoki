//go:build postgres

package datastoretest

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func isolatePostgresTestURI(t testing.TB, uri string) string {
	t.Helper()
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse DOKIDOKI_TEST_POSTGRES_URI: %v", err)
	}
	conn, err := pgx.Connect(context.Background(), uri)
	if err != nil {
		t.Fatalf("connect PostgreSQL for schema isolation: %v", err)
	}
	schema := "dk_test_" + strings.ToLower(datastore.NewID()[:12])
	if _, err := conn.Exec(context.Background(), "CREATE SCHEMA "+schema); err != nil {
		_ = conn.Close(context.Background())
		t.Fatalf("create isolated PostgreSQL test schema %s: %v", schema, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer conn.Close(ctx)
		// Best-effort ephemeral test schema cleanup during test teardown.
		_, _ = conn.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	})
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

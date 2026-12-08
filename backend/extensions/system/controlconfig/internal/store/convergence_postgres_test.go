//go:build postgres

package store_test

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/store"
)

func pgSchema(t *testing.T) string {
	t.Helper()
	uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_POSTGRES_URI"))
	if uri == "" {
		t.Fatal("DOKIDOKI_TEST_POSTGRES_URI must be set when running -tags postgres")
	}
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal("invalid PostgreSQL test URI")
	}
	db, err := pgx.Connect(t.Context(), uri)
	if err != nil {
		t.Fatal(err)
	}
	schema := "control_test_" + strings.ToLower(rand.Text())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer db.Close(ctx)
		if _, err := db.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func TestPostgresControlConfigInterleaving(t *testing.T) {
	uri := pgSchema(t)
	a, b := replicas(t, store.NewPostgresBackend(uri), store.NewPostgresBackend(uri))
	checkInterleaving(t, a, b)
}

func TestPostgresJournalPublicationOrder(t *testing.T) {
	uri := pgSchema(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	b := store.NewPostgresBackend(uri)
	if err := b.Open(ctx); err != nil {
		t.Fatal(err)
	}
	defer b.Close(context.Background())
	db, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(context.Background())
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `INSERT INTO control_change_events(kind,target_key,target_version,reload_mode,created_at) VALUES('flag','first',1,'hot_reload',1)`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := b.InsertFlag(ctx, runtimecfg.FeatureFlag{Key: "second", Version: 1}, runtimecfg.FeatureFlagRevision{Key: "second", Version: 1, Action: "create"})
		done <- err
	}()
	for {
		select {
		case err := <-done:
			t.Fatalf("later event published while earlier transaction uncommitted: %v", err)
		default:
		}
		var blocked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE relation='control_change_events'::regclass AND NOT granted)`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	events, err := b.ListChangeEventsSince(ctx, 0, 10)
	if err != nil || len(events) != 2 || events[0].TargetKey != "first" || events[1].TargetKey != "second" {
		t.Fatalf("events %+v: %v", events, err)
	}
}

func TestPostgresListenerReopensAfterDisconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	uri := pgSchema(t)
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	client, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())
	name := "watch_" + rand.Text()
	query := u.Query()
	query.Set("application_name", name)
	u.RawQuery = query.Encode()
	listener := store.NewPostgresBackend(u.String())
	done := make(chan error, 1)
	wakeup := make(chan int64, 8)
	go func() {
		defer close(done)
		done <- listener.WatchPush(ctx, func(seq int64) {
			select {
			case wakeup <- seq:
			case <-ctx.Done():
			}
		})
	}()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("PostgreSQL listener did not shut down")
		}
	}()
	wait := func(want int64) {
		t.Helper()
		for {
			select {
			case seq := <-wakeup:
				if seq == want {
					return
				}
			case err := <-done:
				t.Fatalf("listener exited before wakeup %d: %v", want, err)
			case <-ctx.Done():
				t.Fatalf("timeout waiting for wakeup %d: %v", want, ctx.Err())
			}
		}
	}
	wait(0)
	var disconnected bool
	err = client.QueryRow(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name=$1 AND datname=current_database() AND usename=current_user`, name).Scan(&disconnected)
	if err != nil || !disconnected {
		t.Fatalf("disconnect test listener: %v, %v", disconnected, err)
	}
	wait(0)
	if _, err := client.Exec(ctx, `SELECT pg_notify('dokidoki_controlcfg_events','12345678')`); err != nil {
		t.Fatal(err)
	}
	wait(12345678)
}

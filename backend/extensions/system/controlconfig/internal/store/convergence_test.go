package store_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/store"
)

type readFailure struct {
	runtimecfg.Backend
	fail bool
}

func (b *readFailure) GetNamespace(ctx context.Context, ns string) (runtimecfg.NamespaceRecord, bool, error) {
	if b.fail {
		return runtimecfg.NamespaceRecord{}, false, runtimecfg.ErrUnavailable
	}
	return b.Backend.GetNamespace(ctx, ns)
}

func replicas(t *testing.T, first, second runtimecfg.Backend) (*store.Service, *store.Service) {
	t.Helper()
	open := func(b runtimecfg.Backend) *store.Service {
		if err := b.Open(t.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := b.Close(context.Background()); err != nil {
				t.Error(err)
			}
		})
		svc, err := store.NewService(store.Options{Backend: b, Schemas: newTestSchemas(t), Settings: store.Settings{MasterKey: "control-config-test"}})
		if err != nil {
			t.Fatal(err)
		}
		return svc
	}
	return open(first), open(second)
}

func writeSample(t *testing.T, s *store.Service, limit int64) {
	t.Helper()
	if _, err := s.PutNamespace(t.Context(), "integrations.sample", map[string]any{"poolLimit": limit}, runtimecfg.PutNamespaceOptions{}); err != nil {
		t.Fatal(err)
	}
}

func checkInterleaving(t *testing.T, a, b *store.Service) {
	t.Helper()
	snap := runtimecfg.NewSnapshot(b, "integrations.sample", sampleCfg{})
	writeSample(t, a, 19)
	if _, err := b.CreateFlag(t.Context(), runtimecfg.CreateFlagInput{Key: "demo.flag"}); err != nil {
		t.Fatal(err)
	}
	if got := b.ClusterStatus(); got.AppliedSeq != 2 || !got.RestartRequired || snap.Version() != 1 || snap.Get().PoolLimit != 19 {
		t.Errorf("local write skipped remote event: %+v, snap=%+v v%d", got, snap.Get(), snap.Version())
	}
}

func TestSQLiteControlConfigInterleaving(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control.db")
	a, b := replicas(t, store.NewSQLiteBackend(path), store.NewSQLiteBackend(path))
	checkInterleaving(t, a, b)
}

func TestRefreshFailureRetainsWatermarkAndReloadRepairsMissingJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control.db")
	backend := &readFailure{Backend: store.NewSQLiteBackend(path)}
	a, b := replicas(t, store.NewSQLiteBackend(path), backend)
	snap := runtimecfg.NewSnapshot(b, "integrations.sample", sampleCfg{})
	writeSample(t, a, 31)
	backend.fail = true
	if _, err := b.CreateFlag(t.Context(), runtimecfg.CreateFlagInput{Key: "sample.one"}); !errors.Is(err, runtimecfg.ErrUnavailable) || b.ClusterStatus().AppliedSeq != 0 {
		t.Errorf("refresh failure acknowledged: %v, %+v", err, b.ClusterStatus())
	}
	backend.fail = false
	if _, err := b.SyncNow(t.Context()); err != nil || snap.Get().PoolLimit != 31 {
		t.Errorf("retry did not converge: %v, %+v", err, snap.Get())
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	writeSample(t, a, 32)
	if _, err := db.ExecContext(t.Context(), "DELETE FROM control_change_events WHERE change_seq=3"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateFlag(t.Context(), runtimecfg.CreateFlagInput{Key: "sample.two"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SyncNow(t.Context()); err != nil || snap.Get().PoolLimit != 32 {
		t.Errorf("gap did not refresh all snapshots: %v, %+v", err, snap.Get())
	}
	if _, err := db.ExecContext(t.Context(), `UPDATE control_config_namespaces SET version=3,raw_json='{"poolLimit":33}' WHERE namespace='integrations.sample'`); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Reload(t.Context()); err != nil || snap.Get().PoolLimit != 33 {
		t.Errorf("manual reload missed state without journal: %v, %+v", err, snap.Get())
	}
}

func TestCheckedSubscriberFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control.db")
	_, b := replicas(t, store.NewSQLiteBackend(path), store.NewSQLiteBackend(path))
	snap := b.SubscribeNamespace("integrations.sample")
	checked, ok := snap.(interface {
		WatchRawChecked(func(context.Context, []byte, int64) error) func()
	})
	if !ok {
		t.Fatal("snapshot cannot report application failure")
	}
	stop := checked.WatchRawChecked(func(context.Context, []byte, int64) error { return runtimecfg.ErrUnavailable })
	rec, err := b.PutNamespace(t.Context(), "integrations.sample", map[string]any{"enabled": true}, runtimecfg.PutNamespaceOptions{})
	if rec.Version != 1 || rec.Namespace != "integrations.sample" {
		t.Errorf("post-commit failure lost durable revision: %v", rec.Version)
	}
	if _, v := snap.Raw(); !errors.Is(err, runtimecfg.ErrUnavailable) || v != 0 || b.ClusterStatus().AppliedSeq != 0 {
		t.Fatalf("failed application published: %v, v%d, %+v", err, v, b.ClusterStatus())
	}
	stop()
	if _, err := b.SyncNow(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, v := snap.Raw(); v != 1 || b.ClusterStatus().AppliedSeq != 1 {
		t.Fatalf("retry failed: v%d, %+v", v, b.ClusterStatus())
	}
}

func pgSchema(t *testing.T) string {
	t.Helper()
	uri := os.Getenv("DOKIDOKI_TEST_POSTGRES_URI")
	if uri == "" {
		t.Skip("DOKIDOKI_TEST_POSTGRES_URI not configured")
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
	// Wait for the writer to block on this transaction or incorrectly commit first.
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

func TestCheckedSubscriptionDuringPublication(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control.db")
	_, b := replicas(t, store.NewSQLiteBackend(path), store.NewSQLiteBackend(path))
	snap := b.SubscribeNamespace("integrations.sample").(runtimecfg.CheckedRawSnapshot)
	var seen int64
	stop := snap.WatchRawChecked(func(_ context.Context, _ []byte, _ int64) error {
		unsubscribe := snap.WatchRawChecked(func(_ context.Context, _ []byte, v int64) error { seen = v; return nil })
		t.Cleanup(unsubscribe)
		_, seen = snap.Raw()
		return nil
	})
	t.Cleanup(stop)
	writeSample(t, b, 20)
	if seen != 1 {
		t.Fatalf("subscriber installed during application missed version 1: %d", seen)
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

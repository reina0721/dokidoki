package mongostore

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/ledger"
	bolt "go.etcd.io/bbolt"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type fixtureSettings struct {
	Database, Reader, Role, Journal string
	Days, Capacity                  int
}
type appender interface {
	Append(context.Context, audit.Fact) error
}
type journalStore = ledger.Store
type Store struct {
	*journalStore
	primary appender
	cfg     fixtureSettings
}

func newHarness(t *testing.T, cfg fixtureSettings, log *slog.Logger) *Store {
	t.Helper()
	view := func(ctx context.Context) (transaction.View, error) {
		if s := mongo.SessionFromContext(ctx); s != nil && s.TransactionRunning() {
			return transaction.Active, nil
		}
		return transaction.Public, nil
	}
	store := ledger.New(ledger.Settings{Journal: cfg.Journal, Capacity: cfg.Capacity}, log, nil, view)
	return &Store{journalStore: store, cfg: cfg}
}

type fixtureTarget struct{ *Store }

func (f fixtureTarget) Enabled() bool                       { return true }
func (f fixtureTarget) RequireJoined(context.Context) error { return nil }
func (f fixtureTarget) Prepare(context.Context) (audit.DestinationIdentity, error) {
	return audit.DestinationIdentity{Logical: f.cfg.Database, Physical: "mongo." + f.cfg.Database, Legacy: f.cfg.Database}, nil
}
func (f fixtureTarget) Append(ctx context.Context, fact audit.Fact) error {
	return f.primary.Append(ctx, fact)
}
func (s *Store) Open(ctx context.Context, biz *mongo.Database) error {
	p, err := setup(ctx, biz, Settings{Database: s.cfg.Database, Reader: s.cfg.Reader, Role: s.cfg.Role, Days: s.cfg.Days}, nil)
	if err != nil {
		return err
	}
	s.primary = p
	target := fixtureTarget{s}
	id, _ := target.Prepare(ctx)
	return s.journalStore.Open(target, id)
}
func local(t *testing.T, cfg fixtureSettings, where appender, log *slog.Logger) *Store {
	t.Helper()
	s := newHarness(t, cfg, log)
	s.primary = where
	target := fixtureTarget{s}
	id, _ := target.Prepare(t.Context())
	if err := s.journalStore.Open(target, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	startWriter(t, s)
	return s
}
func diskReceipts(path string) ([]audit.Fact, error) {
	db, err := bolt.Open(path, 0600, &bolt.Options{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var facts []audit.Fact
	err = db.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("pending")).ForEach(func(k, v []byte) error {
			var f audit.Fact
			if err := json.Unmarshal(v, &f); err != nil {
				return err
			}
			facts = append(facts, f)
			return nil
		})
	})
	return facts, err
}

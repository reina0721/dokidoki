package pool_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/sqlstore/internal/pool"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func TestSQLStoreMultiDatabaseIsolationAndCrossOwnerFirewall(t *testing.T) {
	dir := t.TempDir()
	idPath := filepath.Join(dir, "identity.db")
	billPath := filepath.Join(dir, "billing.db")

	top := storageport.Topology{
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"ctrl": {
				ID: "ctrl", Driver: "sqlite", Kind: storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal, Path: filepath.Join(dir, "control.db"),
			},
			"identity_sql": {
				ID: "identity_sql", Driver: "sqlite", Kind: storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal, Path: idPath,
			},
			"billing_sql": {
				ID: "billing_sql", Driver: "sqlite", Kind: storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal, Path: billPath,
			},
		},
		Bindings: storageport.Bindings{
			Config: "ctrl",
			Groups: map[string]string{
				"identity": "identity_sql",
				"billing":  "billing_sql",
			},
		},
	}

	router := storageport.NewRouter(top)
	setups := pool.NewSetupCollection()
	scopeID := spi.ConsumerScope{UnitID: "domains.accounts.store", ManifestID: "domains.accounts", Group: "identity"}
	scopeBill := spi.ConsumerScope{UnitID: "domains.billing.store", ManifestID: "domains.billing", Group: "billing"}

	if err := setups.AddScopedSetup(scopeID, sqlconn.Preparation{
		ID: "accounts.tables", Order: 10,
		Ensure: func(ctx context.Context, conn sqlconn.Connection) error {
			_, err := sqlconn.DB(conn).ExecContext(ctx, `CREATE TABLE IF NOT EXISTS accounts (id TEXT PRIMARY KEY)`)
			return err
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := setups.AddScopedSetup(scopeBill, sqlconn.Preparation{
		ID: "billing.tables", Order: 10,
		Ensure: func(ctx context.Context, conn sqlconn.Connection) error {
			_, err := sqlconn.DB(conn).ExecContext(ctx, `CREATE TABLE IF NOT EXISTS invoices (id TEXT PRIMARY KEY)`)
			return err
		},
	}); err != nil {
		t.Fatal(err)
	}

	reg := pool.NewRegistry(router, setups)
	connA, err := reg.BindConnection(scopeID)
	if err != nil || connA == nil {
		t.Fatalf("BindConnection identity: %v", err)
	}
	txA, err := reg.BindTransactor(scopeID)
	if err != nil || txA == nil {
		t.Fatalf("BindTransactor identity: %v", err)
	}
	connB, err := reg.BindConnection(scopeBill)
	if err != nil || connB == nil {
		t.Fatalf("BindConnection billing: %v", err)
	}
	txB, err := reg.BindTransactor(scopeBill)
	if err != nil || txB == nil {
		t.Fatalf("BindTransactor billing: %v", err)
	}

	app, err := host.New(host.Plan{
		Units: []host.Unit{{ID: "system.sqlstore.pool", Init: reg.Init}},
	}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("host start: %v", err)
	}
	defer func() { _ = app.Stop(t.Context()) }()

	// Verify physical DB isolation: accounts table only in identity.db, invoices only in billing.db.
	var tbl string
	if err := sqlconn.DB(connA).QueryRowContext(t.Context(), `SELECT name FROM sqlite_master WHERE type='table' AND name='invoices'`).Scan(&tbl); err == nil {
		t.Fatalf("billing table leaked into identity.db!")
	}
	if err := sqlconn.DB(connB).QueryRowContext(t.Context(), `SELECT name FROM sqlite_master WHERE type='table' AND name='accounts'`).Scan(&tbl); err == nil {
		t.Fatalf("identity table leaked into billing.db!")
	}

	// Verify Cross-Owner Transaction Firewall!
	err = txA.Within(t.Context(), func(txCtx context.Context) error {
		exA, err := sqlconn.Executor(txCtx, connA)
		if err != nil {
			return err
		}
		if _, err := exA.ExecContext(txCtx, `INSERT INTO accounts (id) VALUES ('acc-1')`); err != nil {
			return err
		}
		// Attempting to share Extension A's transaction with Extension B MUST fail closed!
		if _, err := sqlconn.Executor(txCtx, connB); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			t.Fatalf("expected ErrCrossOwnerTransaction from foreign Executor, got %v", err)
		}
		if err := txB.Within(txCtx, func(context.Context) error { return nil }); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			t.Fatalf("expected ErrCrossOwnerTransaction from foreign Within, got %v", err)
		}
		// Explicitly detaching context allows independent out-of-band write on Extension B's store.
		indCtx := sqlconn.Independent(txCtx)
		exB, err := sqlconn.Executor(indCtx, connB)
		if err != nil {
			return err
		}
		_, err = exB.ExecContext(indCtx, `INSERT INTO invoices (id) VALUES ('inv-1')`)
		return err
	})
	if err != nil {
		t.Fatalf("txA failed: %v", err)
	}
	if err := reg.Probe(t.Context()); err != nil {
		t.Fatalf("Probe failed: %v", err)
	}
}

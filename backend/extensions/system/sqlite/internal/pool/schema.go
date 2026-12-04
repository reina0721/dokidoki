package pool

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/extensions/system/sqlite/api"
)

// Setups collects passive declarations without opening a file during binding.
type Setups struct {
	mu     sync.Mutex
	frozen bool
	items  map[string]api.Setup
}

func (s *Setups) AddSetup(item api.Setup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return errors.New("SQLite schema preparations are closed")
	}
	if item.ID == "" || strings.TrimSpace(item.ID) != item.ID || item.Version < 1 || len(item.Statements) == 0 {
		return errors.New("invalid SQLite schema preparation")
	}
	if _, ok := s.items[item.ID]; ok {
		return fmt.Errorf("duplicate SQLite schema preparation %q", item.ID)
	}
	for _, stmt := range item.Statements {
		if strings.TrimSpace(stmt) == "" {
			return fmt.Errorf("empty statement in SQLite schema preparation %q", item.ID)
		}
	}
	if s.items == nil {
		s.items = make(map[string]api.Setup)
	}
	item.Statements = slices.Clone(item.Statements)
	s.items[item.ID] = item
	return nil
}

func (*Setups) Identity(item api.Setup) string { return item.ID }

func (s *Setups) freeze() []api.Setup {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frozen = true
	items := make([]api.Setup, 0, len(s.items))
	for _, item := range s.items {
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b api.Setup) int { return strings.Compare(a.ID, b.ID) })
	return items
}

const metaDDL = `CREATE TABLE IF NOT EXISTS dokidoki_schema (id TEXT PRIMARY KEY, version INTEGER NOT NULL, digest TEXT NOT NULL) WITHOUT ROWID`
const writerDDL = `CREATE TABLE IF NOT EXISTS dokidoki_write_probe (probe INTEGER PRIMARY KEY CHECK(probe = 1))`

func prepare(ctx context.Context, db *sql.DB, items []api.Setup, writable bool) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: !writable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if writable {
		for _, ddl := range []string{metaDDL, writerDDL} {
			if _, err := tx.ExecContext(ctx, ddl); err != nil {
				return err
			}
		}
	}
	for _, item := range items {
		if err := prepareItem(ctx, tx, item, writable); err != nil {
			return fmt.Errorf("SQLite preparation %q: %w", item.ID, err)
		}
	}
	return tx.Commit()
}

func prepareItem(ctx context.Context, tx *sql.Tx, item api.Setup, writable bool) error {
	data, _ := json.Marshal(item.Statements)
	hash := sha256.Sum256(data)
	sum := hex.EncodeToString(hash[:])
	var version int
	var stored string
	err := tx.QueryRowContext(ctx, `SELECT version,digest FROM dokidoki_schema WHERE id=?`, item.ID).Scan(&version, &stored)
	if err == nil {
		if version != item.Version || sum != stored {
			return errors.New("registered schema definition differs from stored version or digest")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) || !writable {
		return err
	}
	for _, statement := range item.Statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO dokidoki_schema(id,version,digest) VALUES(?,?,?)`, item.ID, item.Version, sum)
	return err
}

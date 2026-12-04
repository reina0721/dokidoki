package mongostore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/policy"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Settings struct {
	Database, Reader, Role, Logical string
	Days                            int
}
type Database interface{ Database() *mongo.Database }
type Destination struct {
	Config Settings
	DB     Database
	Clock  clock.Source
	sink   *primary
}

func Parse(ctx context.Context, s config.Section) (Settings, error) {
	var cfg Settings
	cfg.Database, _ = s.Lookup("AUDIT_DATABASE")
	cfg.Reader, _ = s.Lookup("AUDIT_READER_USER")
	cfg.Role, _ = s.Lookup("AUDIT_READER_ROLE")
	cfg.Logical, _ = s.Lookup("AUDIT_DESTINATION_ID")
	days, _ := s.Lookup("AUDIT_RETENTION_DAYS")
	journal, _ := s.Lookup("AUDIT_JOURNAL_PATH")
	capacity, _ := s.Lookup("AUDIT_JOURNAL_CAPACITY")
	if cfg == (Settings{}) && days == "" && journal == "" && capacity == "" {
		return cfg, ctx.Err()
	}
	for _, field := range [][2]string{{"AUDIT_DATABASE", cfg.Database}, {"AUDIT_READER_USER", cfg.Reader}, {"AUDIT_READER_ROLE", cfg.Role}} {
		if !policy.Name(field[1]) || strings.Contains(field[1], ".") || field[0] == "AUDIT_DATABASE" && slices.Contains([]string{"admin", "config", "local"}, field[1]) {
			return Settings{}, &config.FieldError{Field: field[0]}
		}
	}
	if err := policy.JournalPath(journal); err != nil {
		return Settings{}, err
	}
	if cfg.Logical != "" && !policy.Name(cfg.Logical) {
		return Settings{}, &config.FieldError{Field: "AUDIT_DESTINATION_ID"}
	}
	var err error
	cfg.Days, err = policy.Days(days)
	if err != nil {
		return Settings{}, err
	}
	if _, err = policy.Capacity(capacity); err != nil {
		return Settings{}, err
	}
	return cfg, ctx.Err()
}

func (d *Destination) Enabled() bool { return d.Config.Database != "" }
func (d *Destination) RequireJoined(ctx context.Context) error {
	s := mongo.SessionFromContext(ctx)
	if s == nil || !s.TransactionRunning() {
		return transaction.ErrNotJoined
	}
	if d.DB == nil || d.DB.Database() == nil || s.Client() != d.DB.Database().Client() {
		return transaction.ErrForeignOwner
	}
	return nil
}

func (d *Destination) Prepare(ctx context.Context) (audit.DestinationIdentity, error) {
	if d.DB == nil {
		return audit.DestinationIdentity{}, errors.New("missing audit database")
	}
	biz := d.DB.Database()
	p, err := setup(ctx, biz, d.Config, d.Clock)
	if err != nil {
		return audit.DestinationIdentity{}, err
	}
	// Native userId survives credential rotation and member changes. Recreating
	// the same reader account on an unrelated or restored deployment receives
	// a distinct ID and requires an independently reconciled journal.
	digest := sha256.Sum256([]byte(p.readerID + "\x00" + d.Config.Database + "\x00" + d.Config.Role))
	physical := "mongo." + hex.EncodeToString(digest[:])
	logical := d.Config.Logical
	if logical == "" {
		logical = physical
	}
	d.sink = p
	return audit.DestinationIdentity{Logical: logical, Physical: physical, Legacy: d.Config.Database, Explicit: d.Config.Logical != ""}, nil
}
func (d *Destination) Append(ctx context.Context, f audit.Fact) error {
	if d.sink == nil {
		return errors.New("audit destination is unavailable")
	}
	return d.sink.Append(ctx, f)
}

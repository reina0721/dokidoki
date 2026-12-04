package auditstore

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/policy"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/ledger"
)

type Settings = ledger.Settings

func Load(ctx context.Context, s config.Section) (Settings, error) {
	path, _ := s.Lookup("AUDIT_JOURNAL_PATH")
	limit, _ := s.Lookup("AUDIT_JOURNAL_CAPACITY")
	if path == "" && limit == "" {
		return Settings{}, ctx.Err()
	}
	if err := policy.JournalPath(path); err != nil {
		return Settings{}, err
	}
	capacity, err := policy.Capacity(limit)
	if err != nil {
		return Settings{}, err
	}
	return Settings{Journal: path, Capacity: capacity}, ctx.Err()
}

package auditstore

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/store"
)

const (
	DefaultRetentionDays   = store.DefaultRetentionDays
	DefaultJournalCapacity = store.DefaultJournalCapacity
	maxRetentionDays       = 365000
	maxJournalCapacity     = 1000000
)

type Settings = store.Settings

// Load parses configuration keys owned by system.auditstore.sink with zero-config defaults
// (180-day retention, 10000 journal capacity, local fallback journal disabled when unset).
func Load(ctx context.Context, s config.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	result := Settings{
		Days:     DefaultRetentionDays,
		Capacity: DefaultJournalCapacity,
	}
	if s == nil {
		return result, ctx.Err()
	}

	rawJournal, _ := s.Lookup("AUDIT_JOURNAL_PATH")
	if trimmed := strings.TrimSpace(rawJournal); trimmed != "" {
		if !filepath.IsAbs(trimmed) || filepath.Clean(trimmed) != trimmed || filepath.Dir(trimmed) == trimmed {
			return Settings{}, &config.FieldError{Field: "AUDIT_JOURNAL_PATH"}
		}
		result.Journal = trimmed
	}

	rawRetention, _ := s.Lookup("AUDIT_RETENTION_DAYS")
	if trimmed := strings.TrimSpace(rawRetention); trimmed != "" {
		days, err := strconv.Atoi(trimmed)
		// Retention uses calendar days. Persisted deadlines have millisecond precision.
		if err != nil || days <= 0 || days > maxRetentionDays {
			return Settings{}, &config.FieldError{Field: "AUDIT_RETENTION_DAYS"}
		}
		result.Days = days
	}

	rawCapacity, _ := s.Lookup("AUDIT_JOURNAL_CAPACITY")
	if trimmed := strings.TrimSpace(rawCapacity); trimmed != "" {
		capVal, err := strconv.Atoi(trimmed)
		if err != nil || capVal <= 0 || capVal > maxJournalCapacity {
			return Settings{}, &config.FieldError{Field: "AUDIT_JOURNAL_CAPACITY"}
		}
		result.Capacity = capVal
	}

	return result, ctx.Err()
}

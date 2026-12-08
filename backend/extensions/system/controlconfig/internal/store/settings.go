package store

import (
	"context"
	"strings"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const DefaultDataDir = "./data"

// Settings holds Tier 0 configuration for the control-plane config service.
type Settings struct {
	DataDir      string
	MasterKey    string
	MasterKeyID  string
	SyncInterval time.Duration
}

// ParseSettings parses Tier 0 settings for system/controlconfig without performing filesystem I/O.
func ParseSettings(ctx context.Context, section configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	lookup := func(k string) string {
		if section == nil {
			return ""
		}
		v, _ := section.Lookup(k)
		return strings.TrimSpace(v)
	}
	interval := DefaultSyncInterval
	if raw := lookup("CONFIG_SYNC_INTERVAL"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return Settings{}, &configport.FieldError{Field: "CONFIG_SYNC_INTERVAL"}
		}
		interval = d
	}
	dataDir := lookup("DATA_DIR")
	if dataDir == "" {
		dataDir = DefaultDataDir
	}
	return Settings{
		DataDir:      dataDir,
		MasterKey:    lookup("CONFIG_MASTER_KEY"),
		MasterKeyID:  lookup("CONFIG_MASTER_KEY_ID"),
		SyncInterval: interval,
	}, nil
}

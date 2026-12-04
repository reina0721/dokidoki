package indexstate

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"strconv"
	"time"
)

type Settings struct {
	Hold, Lease, Backoff, MaxBackoff time.Duration
	MaxAttempts                      int
}

func Defaults() Settings {
	return Settings{Hold: 30 * time.Second, Lease: 30 * time.Second, Backoff: time.Second, MaxBackoff: time.Minute, MaxAttempts: 8}
}

func (cfg Settings) Normalized() Settings {
	def := Defaults()
	if cfg.Hold == 0 {
		cfg.Hold = def.Hold
	}
	if cfg.Lease == 0 {
		cfg.Lease = def.Lease
	}
	if cfg.Backoff == 0 {
		cfg.Backoff = def.Backoff
	}
	if cfg.MaxBackoff == 0 {
		cfg.MaxBackoff = def.MaxBackoff
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = def.MaxAttempts
	}
	return cfg
}
func Load(ctx context.Context, section config.Section) (Settings, error) {
	cfg := Defaults()
	for _, item := range []struct {
		key    string
		target *time.Duration
	}{
		{"VIDEO_INDEX_REPAIR_HOLD", &cfg.Hold},
		{"VIDEO_INDEX_REPAIR_LEASE", &cfg.Lease},
		{"VIDEO_INDEX_REPAIR_BACKOFF", &cfg.Backoff},
		{"VIDEO_INDEX_REPAIR_MAX_BACKOFF", &cfg.MaxBackoff},
	} {
		value, ok := section.Lookup(item.key)
		if !ok {
			continue
		}
		d, err := time.ParseDuration(value)
		if err != nil || d < time.Millisecond || d%time.Millisecond != 0 {
			return cfg, &config.FieldError{Field: item.key}
		}
		*item.target = d
	}
	if cfg.Backoff > cfg.MaxBackoff {
		return cfg, &config.FieldError{Field: "VIDEO_INDEX_REPAIR_MAX_BACKOFF"}
	}
	if v, ok := section.Lookup("VIDEO_INDEX_REPAIR_MAX_ATTEMPTS"); ok {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 {
			return cfg, &config.FieldError{Field: "VIDEO_INDEX_REPAIR_MAX_ATTEMPTS"}
		}
		cfg.MaxAttempts = int(n)
	}
	return cfg, ctx.Err()
}

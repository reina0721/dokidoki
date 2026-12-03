// Package publicdetail shares only revision-checked public video projections.
package publicdetail

import (
	"context"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Settings struct {
	Mode, Namespace string
	Percent         int
}

// A data-source epoch identifies one fenced writer fleet and one restore
// lineage. Operators change it when restoring data or switching the primary.
func Load(ctx context.Context, s config.Section) (Settings, error) {
	cfg := Settings{Mode: "direct", Percent: 100}
	if err := ctx.Err(); err != nil {
		return cfg, err
	}
	if v, ok := s.Lookup("VIDEO_DETAIL_MODE"); ok {
		cfg.Mode = v
	}
	switch cfg.Mode {
	case "direct", "shadow", "flight", "l1":
	default:
		return cfg, &config.FieldError{Field: "VIDEO_DETAIL_MODE"}
	}
	if cfg.Mode == "direct" {
		return cfg, nil
	}
	cfg.Namespace, _ = s.Lookup("VIDEO_DETAIL_WRITER_EPOCH")
	if len(cfg.Namespace) > 96 || strings.IndexFunc(cfg.Namespace, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.')
	}) >= 0 {
		return cfg, &config.FieldError{Field: "VIDEO_DETAIL_WRITER_EPOCH"}
	}
	// No operator acknowledgement that all writers advance both revisions:
	// return the historical reader, including during a mixed-version rollout.
	if cfg.Namespace == "" {
		cfg.Mode = "direct"
		return cfg, nil
	}
	if v, ok := s.Lookup("VIDEO_DETAIL_PERCENT"); ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100 {
			return cfg, &config.FieldError{Field: "VIDEO_DETAIL_PERCENT"}
		}
		cfg.Percent = n
	}
	return cfg, nil
}

func (s Settings) Enabled() bool {
	return s.Mode != "" && s.Mode != "direct" && s.Namespace != "" && s.Percent > 0
}
func (s Settings) Selected(id int64) bool {
	if !s.Enabled() || id <= 0 || id > 1<<53-1 {
		return false
	}
	// Spread sequential KVIDs across repeatable cohorts.
	n := uint64(id) * 11400714819323198485
	return int((n>>32)%100) < s.Percent
}

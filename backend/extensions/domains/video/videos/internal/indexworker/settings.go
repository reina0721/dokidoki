package indexworker

import (
	"context"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Settings struct{ Poll, AttemptTimeout, InventoryInterval time.Duration }
type OpsSettings struct {
	Disabled bool
	Action   string
	ID       int64
}

const (
	pollKey      = "VIDEO_INDEX_REPAIR_POLL"
	timeoutKey   = "VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT"
	inventoryKey = "VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL"
	actionKey    = "VIDEO_INDEX_REPAIR_ACTION"
	idKey        = "VIDEO_INDEX_REPAIR_ID"
	maxID        = int64(1<<53 - 1)
)

func Load(ctx context.Context, section config.Section) (Settings, error) {
	var settings Settings
	for _, item := range []struct {
		key      string
		value    *time.Duration
		fallback time.Duration
	}{
		{pollKey, &settings.Poll, time.Second}, {timeoutKey, &settings.AttemptTimeout, 10 * time.Second},
		{inventoryKey, &settings.InventoryInterval, time.Minute},
	} {
		value, _ := section.Lookup(item.key)
		if value == "" {
			*item.value = item.fallback
			continue
		}
		d, err := time.ParseDuration(value)
		if err != nil || d < time.Millisecond {
			return Settings{}, &config.FieldError{Field: item.key}
		}
		*item.value = d
	}
	return settings, ctx.Err()
}

func (s Settings) validate(lease time.Duration) error {
	if s.Poll < time.Millisecond {
		return &config.FieldError{Field: pollKey}
	}
	if s.AttemptTimeout < time.Millisecond || s.AttemptTimeout >= lease {
		return &config.FieldError{Field: timeoutKey}
	}
	if s.InventoryInterval < time.Millisecond {
		return &config.FieldError{Field: inventoryKey}
	}
	return nil
}

func LoadOps(ctx context.Context, section config.Section) (OpsSettings, error) {
	if section != nil {
		if target, ok := section.Lookup("OPS_TARGET"); ok && target != "" && target != "search-index" {
			return OpsSettings{Disabled: true}, ctx.Err()
		}
	}
	var action, id string
	if section != nil {
		action, _ = section.Lookup(actionKey)
		id, _ = section.Lookup(idKey)
	}
	if action == "" {
		action = "status"
	}
	s := OpsSettings{Action: action}
	if id != "" {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n < 1 || n > maxID {
			return OpsSettings{}, &config.FieldError{Field: idKey}
		}
		s.ID = n
	}
	if err := s.validate(); err != nil {
		return OpsSettings{}, err
	}
	return s, ctx.Err()
}

func (s OpsSettings) validate() error {
	switch s.Action {
	case "status", "inventory":
		if s.ID != 0 {
			return &config.FieldError{Field: idKey}
		}
	case "manual", "replay":
		if s.ID < 0 || s.ID > maxID || s.Action == "replay" && s.ID == 0 {
			return &config.FieldError{Field: idKey}
		}
	default:
		return &config.FieldError{Field: actionKey}
	}
	return nil
}

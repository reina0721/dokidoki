package indexworker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexrepair"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type operator interface {
	Stats(context.Context) (indexrepair.Stats, error)
	Replay(context.Context, int64) (bool, error)
	Manual(context.Context, int64) ([]indexrepair.ManualItem, error)
}

type status struct {
	Inventory     Progress   `json:"inventory"`
	Waiting       int64      `json:"waiting"`
	Running       int64      `json:"running"`
	Manual        int64      `json:"manual"`
	Clean         int64      `json:"clean"`
	OldestWaiting *time.Time `json:"oldestWaiting,omitempty"`
}

type report struct {
	Action   string      `json:"action"`
	Status   *status     `json:"status,omitempty"`
	Replayed *bool       `json:"replayed,omitempty"`
	Page     *Page       `json:"page,omitempty"`
	Manual   *manualPage `json:"manual,omitempty"`
	Failure  string      `json:"failure,omitempty"`
}

type manualPage struct {
	Items     []indexrepair.ManualItem `json:"items"`
	NextAfter int64                    `json:"nextAfter,omitempty"`
}

type opsInventory interface {
	inventory
	Progress(context.Context) (Progress, error)
}

func Ops(cfg OpsSettings, l operator, inventory opsInventory, out io.Writer) (host.Unit, error) {
	if l == nil || inventory == nil || out == nil {
		return host.Unit{}, errors.New("missing video index operator dependency")
	}
	if err := cfg.validate(); err != nil {
		return host.Unit{}, err
	}
	run := func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		r := report{Action: cfg.Action}
		var err error
		switch cfg.Action {
		case "status":
			var s indexrepair.Stats
			s, err = l.Stats(ctx)
			if err == nil {
				var progress Progress
				progress, err = inventory.Progress(ctx)
				if err != nil {
					break
				}
				r.Status = &status{Waiting: s.Waiting, Running: s.Running, Manual: s.Manual, Clean: s.Clean, Inventory: progress}
				if !s.OldestWaiting.IsZero() {
					v := s.OldestWaiting.UTC()
					r.Status.OldestWaiting = &v
				}
			}
		case "manual":
			var items []indexrepair.ManualItem
			items, err = l.Manual(ctx, cfg.ID)
			if err == nil {
				if items == nil {
					items = []indexrepair.ManualItem{}
				}
				r.Manual = &manualPage{Items: items}
				const displayLimit = 32
				if len(items) > displayLimit {
					r.Manual.Items = items[:displayLimit]
					r.Manual.NextAfter = items[displayLimit-1].ID
				}
			}
		case "replay":
			var ok bool
			ok, err = l.Replay(ctx, cfg.ID)
			if err == nil {
				r.Replayed = &ok
			}
		case "inventory":
			var p Page
			p, err = inventory.Page(ctx)
			if err == nil {
				r.Page = &p
			}
		}
		if err != nil {
			r.Failure = "operation_failed"
		}
		if writeErr := json.NewEncoder(out).Encode(r); writeErr != nil {
			return errors.New("video index report unavailable")
		}
		if err != nil {
			return errors.New("video index operation failed")
		}
		return nil
	}
	return host.Unit{ID: "domains.videos.index-ops", Start: run}, nil
}

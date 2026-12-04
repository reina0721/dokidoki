package catalog

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"time"
)

type RawStore interface {
	CreateSnapshot(context.Context, api.TagSnapshot) (int64, error)
	Search(context.Context, string) ([]api.TagSnapshot, error)
	ByIDs(context.Context, []float64) ([]api.TagSnapshot, error)
}
type Repository struct {
	Raw           RawStore
	Snapshots     api.Snapshots
	Clock         clock.Source
	Observer      telemetry.Observer
	SearchTimeout time.Duration
}

func (s Repository) Create(ctx context.Context, names []api.TagLanguage) (int64, error) {
	t := s.Snapshots.Snapshot(api.TagSnapshot{TagNameList: names, EditDateTime: clock.Now(s.Clock).UnixMilli()})
	if t.ID == "" {
		return 0, errors.New("tag identifier generation failed")
	}
	for _, l := range t.TagNameList {
		if l.ID == "" {
			return 0, errors.New("language identifier generation failed")
		}
		for _, n := range l.TagName {
			if n.ID == "" {
				return 0, errors.New("name identifier generation failed")
			}
		}
	}
	return s.Raw.CreateSnapshot(ctx, t)
}
func (s Repository) ByIDs(ctx context.Context, ids []float64) ([]api.TagSnapshot, error) {
	return s.Raw.ByIDs(ctx, ids)
}
func (s Repository) Search(ctx context.Context, pattern string) (rows []api.TagSnapshot, err error) {
	if s.SearchTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.SearchTimeout)
		defer cancel()
	}
	if s.Observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, s.Observer, start, err) }()
	}

	if s.SearchTimeout <= 0 {
		return s.Raw.Search(ctx, pattern)
	}
	// A completed cursor can race the context timer callback. The explicitly
	// configured budget uses the same monotonic deadline at both boundaries.
	deadline, _ := ctx.Deadline()
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if !time.Now().Before(deadline) {
		return nil, context.DeadlineExceeded
	}
	rows, err = s.Raw.Search(ctx, pattern)
	if err == nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil && !time.Now().Before(deadline) {
		return nil, context.DeadlineExceeded
	}
	return rows, err
}

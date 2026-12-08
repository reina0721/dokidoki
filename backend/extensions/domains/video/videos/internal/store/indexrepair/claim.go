package indexrepair

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
)

type Claim = indexstate.Claim

func (l *Ledger) Claim(ctx context.Context) (Claim, bool, error) {
	st, err := l.requireStore()
	if err != nil {
		return Claim{}, false, err
	}
	opCtx := l.independent(ctx)
	coll := st.Collection(WorkCollection)

	for attempt := 0; attempt < maxCASRetries; attempt++ {
		now := time.Now().UTC()
		due := datastore.And(
			datastore.Gt("_id", int64(0)),
			datastore.Lte("_id", maxID),
			datastore.In("state", []string{"waiting", "running"}),
			datastore.Exists("dueAt", true),
			datastore.Ne("dueAt", nil),
			datastore.Lte("dueAt", now),
		)
		var cand record
		err := coll.FindOne(opCtx, due, datastore.FindOneOptions{
			Sort: []datastore.SortField{datastore.Asc("dueAt"), datastore.Asc("_id")},
		}, &cand)
		if errors.Is(err, datastore.ErrNotFound) {
			return Claim{}, false, nil
		}
		if err != nil {
			return Claim{}, false, err
		}

		casFilter := datastore.And(
			datastore.Eq("_id", cand.ID),
			datastore.Eq("generation", cand.Generation),
			datastore.Eq("state", cand.State),
			eqOrZeroInt("attempts", cand.Attempts),
			eqOrEmptyStr("token", cand.Token),
			datastore.Lte("dueAt", now),
		)

		var mut datastore.Mutation
		if cand.Attempts >= l.cfg.MaxAttempts {
			mut = datastore.NewMutation().
				Set("dirty", true).
				Set("state", "manual").
				Set("token", "").
				Set("dueAt", nil).
				Set("reason", "expired")
		} else {
			mut = datastore.NewMutation().
				Set("dirty", true).
				Set("state", "running").
				Set("token", datastore.NewID()).
				Set("attempts", cand.Attempts+1).
				Set("dueAt", now.Add(l.cfg.Lease)).
				Set("reason", "")
		}

		var r record
		err = coll.FindOneAndUpdate(opCtx, casFilter, mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &r)
		if errors.Is(err, datastore.ErrNotFound) {
			continue
		}
		if err != nil {
			return Claim{}, false, err
		}
		if r.State == "manual" {
			return Claim{}, false, nil
		}
		return Claim{ID: r.ID, Generation: r.Generation, Token: r.Token, Attempts: r.Attempts}, true, nil
	}
	return Claim{}, false, nil
}

func owned(c Claim, now time.Time) datastore.Filter {
	if strings.TrimSpace(c.Token) == "" {
		return datastore.Eq("_id", int64(-1))
	}
	return datastore.And(
		datastore.Eq("_id", c.ID),
		datastore.Eq("generation", c.Generation),
		datastore.Eq("state", "running"),
		datastore.Eq("token", c.Token),
		datastore.Eq("attempts", c.Attempts),
		datastore.Exists("dueAt", true),
		datastore.Ne("dueAt", nil),
		datastore.Gt("dueAt", now),
	)
}

func (l *Ledger) Owns(ctx context.Context, c Claim) (bool, error) {
	st, err := l.requireStore()
	if err != nil {
		return false, err
	}
	var row struct {
		ID int64 `store:"_id"`
	}
	err = st.Collection(WorkCollection).FindOne(
		l.independent(ctx),
		owned(c, time.Now().UTC()),
		datastore.FindOneOptions{Projection: []string{"_id"}},
		&row,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (l *Ledger) Finish(ctx context.Context, c Claim) (bool, error) {
	now := time.Now().UTC()
	return l.transition(ctx, owned(c, now), cleanMutation(now))
}

func failureClasses() []string {
	return []string{"upstream", "timeout", "canceled", "database", "uncertain"}
}

func reasonClass(s string) string {
	if slices.Contains(failureClasses(), s) {
		return s
	}
	return "unknown"
}

func (l *Ledger) delay(attempts int) time.Duration {
	d := min(l.cfg.Backoff, l.cfg.MaxBackoff)
	for i := 1; i < attempts && d < l.cfg.MaxBackoff; i++ {
		if d > l.cfg.MaxBackoff/2 {
			return l.cfg.MaxBackoff
		}
		d *= 2
	}
	return d
}

func (l *Ledger) Fail(ctx context.Context, c Claim, reason string) (bool, error) {
	now := time.Now().UTC()
	mut := datastore.NewMutation().
		Set("waitingSince", now).
		Set("reason", reasonClass(reason)).
		Set("token", "")
	if c.Attempts >= l.cfg.MaxAttempts {
		mut = mut.Set("state", "manual").Set("dueAt", nil)
	} else {
		mut = mut.Set("state", "waiting").Set("dueAt", now.Add(l.delay(c.Attempts)))
	}
	return l.transition(ctx, owned(c, now), mut)
}

type Stats = indexstate.Stats

func (l *Ledger) Stats(ctx context.Context) (Stats, error) {
	st, err := l.requireStore()
	if err != nil {
		return Stats{}, err
	}
	var rows []struct {
		State  string    `store:"_id"`
		Count  int64     `store:"count"`
		Oldest time.Time `store:"oldest"`
	}
	if err := st.Collection(WorkCollection).AggregateGroup(l.independent(ctx), datastore.GroupQuery{
		GroupBy: []string{"state"},
		Metrics: []datastore.GroupMetric{
			{As: "count", Func: datastore.AggCount},
			{As: "oldest", Func: datastore.AggMin, Field: "waitingSince"},
		},
	}, &rows); err != nil {
		return Stats{}, err
	}
	var stats Stats
	for _, r := range rows {
		switch r.State {
		case "waiting":
			stats.Waiting, stats.OldestWaiting = r.Count, r.Oldest
		case "running":
			stats.Running = r.Count
		case "manual":
			stats.Manual = r.Count
		case "clean":
			stats.Clean = r.Count
		default:
			return Stats{}, errors.New("unexpected video index repair state")
		}
	}
	return stats, nil
}

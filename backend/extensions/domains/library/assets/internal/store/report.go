package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

func (s Store) Report() maintenance.Retention {
	return maintenance.Retention{ID: "assets", Version: 1, Explicit: true, Count: s.count}
}

// Each bounded aggregation groups only our fixed vocabulary. No client-supplied
// URL, owner, object name, or provider credential appears in an operator report.
func (s Store) count(ctx context.Context, asOf time.Time) ([]maintenance.Tally, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var facts []maintenance.Tally
	for _, q := range []struct {
		col, field string
		labels     []string
	}{
		{reservations, "status", []string{"reserved", "issued", "issuing-unknown"}},
		{references, "source", []string{"pending", "default", "external", "historical", "ownership-mismatch"}},
		{reservations, "correlation", []string{"unknown"}},
		{references, "entityStage", []string{"approved", "archived"}},
	} {
		counts := map[string]int64{}
		for _, k := range q.labels {
			counts[k] = 0
		}
		var rows []struct {
			Key   string `store:"_id"`
			Count int64  `store:"n"`
		}
		err := ds.Collection(q.col).AggregateGroup(ctx, datastore.GroupQuery{
			Match:   datastore.In(q.field, q.labels),
			GroupBy: []string{q.field},
			Metrics: []datastore.GroupMetric{
				{Func: datastore.AggCount, As: "n"},
			},
		}, &rows)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			counts[row.Key] = row.Count
		}
		for _, label := range q.labels {
			facts = append(facts, maintenance.Tally{Group: q.col, Class: label, Count: counts[label]})
		}
	}
	n, err := ds.Collection(reservations).Count(ctx, datastore.Lte("expiresAt", asOf.UTC()))
	if err != nil {
		return nil, err
	}
	facts = append(facts, maintenance.Tally{Group: reservations, Class: "past-ticket-expiry", Count: n})
	var oldest struct {
		Created time.Time `store:"createdAt"`
	}
	err = ds.Collection(reservations).FindOne(
		ctx,
		datastore.And(
			datastore.In("status", []string{"reserved", "issuing-unknown"}),
			datastore.Exists("createdAt", true),
			datastore.Gt("createdAt", time.Time{}),
		),
		datastore.FindOneOptions{
			Projection: []string{"createdAt"},
			Sort:       []datastore.SortField{{Field: "createdAt"}},
		},
		&oldest,
	)
	var seconds int64
	if err == nil {
		seconds = max(0, int64(asOf.Sub(oldest.Created)/time.Second))
	} else if !errors.Is(err, datastore.ErrNotFound) {
		return nil, err
	}
	return append(facts, maintenance.Tally{Group: reservations, Class: "oldest-pending-age-seconds", Count: seconds}), nil
}

func (s Store) Inventory(sources []media.Source) maintenance.Retention {
	ordered := slices.Clone(sources)
	slices.SortFunc(ordered, func(a, b media.Source) int { return strings.Compare(a.ID, b.ID) })
	report := s.Report()
	report.Count = func(ctx context.Context, asOf time.Time) ([]maintenance.Tally, error) {
		facts, err := s.count(ctx, asOf)
		if err != nil {
			return nil, err
		}
		for _, source := range ordered {
			if source.Reader == nil {
				continue
			}
			missing, scanned, err := scanInventory(ctx, source.Reader, s.untracked)
			if err != nil {
				return nil, err
			}
			facts = append(facts, maintenance.Tally{Group: source.ID, Class: "untracked", Count: missing}, maintenance.Tally{Group: source.ID, Class: "scanned-slots", Count: scanned})
		}
		return facts, nil
	}
	return report
}

func scanInventory(ctx context.Context, source media.Reader, check func(context.Context, []media.Use) (int64, error)) (int64, int64, error) {
	var scanned, missing int64
	var failure error
	err := source.AssetUses(ctx, media.MaxPage, func(page media.Page) error {
		if failure != nil {
			return failure
		}
		if failure = ctx.Err(); failure != nil {
			return failure
		}
		if len(page.Uses) == 0 || len(page.Uses) > media.MaxPage || page.Offset != uint64(scanned) {
			failure = errors.New("asset inventory reader repeated or skipped a page")
			return failure
		}
		var count int64
		count, failure = check(ctx, page.Uses)
		if failure != nil {
			return failure
		}
		scanned += int64(len(page.Uses))
		missing += count
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	if failure != nil {
		return 0, 0, failure
	}
	if err = ctx.Err(); err != nil {
		return 0, 0, err
	}
	return missing, scanned, nil
}

func (s Store) untracked(ctx context.Context, uses []media.Use) (int64, error) {
	keys := make([]refKey, 0, len(uses))
	for _, u := range uses {
		keys = append(keys, refKey{Entity: u.Entity, Slot: u.Slot})
	}
	ds, err := s.ds()
	if err != nil {
		return 0, err
	}
	var rows []struct {
		ID    refKey `store:"_id"`
		Asset string `store:"asset"`
	}
	if err := ds.Collection(references).Find(ctx, datastore.In("_id", keys), datastore.FindOptions{Projection: []string{"asset"}}, &rows); err != nil {
		return 0, err
	}
	known := make(map[refKey]string, len(rows))
	for _, row := range rows {
		known[row.ID] = row.Asset
	}
	var count int64
	for _, u := range uses {
		if fingerprint, ok := known[refKey{Entity: u.Entity, Slot: u.Slot}]; !ok || fingerprint != u.Fingerprint {
			count++
		}
	}
	return count, nil
}

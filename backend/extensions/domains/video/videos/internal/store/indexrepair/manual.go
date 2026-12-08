package indexrepair

import (
	"context"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
)

type ManualItem = indexstate.ManualItem

// Manual returns one operator page plus a lookahead row in stable numeric order.
func (l *Ledger) Manual(ctx context.Context, afterID int64) ([]ManualItem, error) {
	if afterID < 0 || afterID > maxID {
		return nil, errID
	}
	st, err := l.requireStore()
	if err != nil {
		return nil, err
	}
	filter := datastore.And(
		datastore.Eq("state", "manual"),
		datastore.Gt("_id", afterID),
		datastore.Lte("_id", maxID),
	)
	var rows []struct {
		ID       int64  `store:"_id"`
		Attempts int    `store:"attempts"`
		Reason   string `store:"reason"`
	}
	if err := st.Collection(WorkCollection).Find(l.independent(ctx), filter, datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Asc("_id")},
		Limit:      33,
		Projection: []string{"_id", "attempts", "reason"},
	}, &rows); err != nil {
		return nil, err
	}
	allowed := append(failureClasses(), "expired", "unknown")
	items := make([]ManualItem, 0, len(rows))
	for _, r := range rows {
		reason := r.Reason
		if !slices.Contains(allowed, reason) {
			reason = "unknown"
		}
		items = append(items, ManualItem{
			ID:       r.ID,
			Attempts: r.Attempts,
			Reason:   reason,
		})
	}
	return items, nil
}

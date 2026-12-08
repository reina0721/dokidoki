package statement

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

type Item = api.Receipt

func validReceipt(i Item) bool {
	if i.Kind != "general" && i.Kind != "factor" || i.Revision < 1 || i.ReservedAt.IsZero() {
		return false
	}
	switch i.Outcome {
	case "reserved":
		return i.Restoration == "pending"
	case "accepted":
		return i.Restoration == "none"
	case "pre_send", "rejected", "unknown":
		return i.Restoration == "restored" || i.Restoration == "superseded" || i.Restoration == "failed"
	}
	return false
}

// Pending returns up to 32 reviewable receipts and one lookahead. A cursor
// refers to immutable ordering fields even after another operator reviews it.
func (l *Ledger) Pending(ctx context.Context, before time.Time, after string) ([]Item, error) {
	if before.IsZero() {
		return nil, errInvalid
	}
	st, err := l.activeStore()
	if err != nil {
		return nil, err
	}
	c := st.Collection(Collection)
	conds := []datastore.Filter{
		datastore.Eq("open", true),
		datastore.Lte("reservedAt", before.UTC()),
	}
	if after != "" {
		if !store.ValidID(after) {
			return nil, errInvalid
		}
		var cursorRow struct {
			ReservedAt time.Time `store:"reservedAt"`
		}
		if err := c.FindOne(ctx, datastore.Eq("_id", after), datastore.FindOneOptions{Projection: []string{"reservedAt"}}, &cursorRow); err != nil {
			return nil, err
		}
		reserved := cursorRow.ReservedAt.UTC()
		if reserved.IsZero() || reserved.After(before) {
			return nil, errInvalid
		}
		conds = append(conds, datastore.Or(
			datastore.Gt("reservedAt", reserved),
			datastore.And(datastore.Eq("reservedAt", reserved), datastore.Gt("_id", after)),
		))
	}
	var rows []struct {
		ID          string    `store:"_id"`
		Kind        string    `store:"kind"`
		Outcome     string    `store:"outcome"`
		Restoration string    `store:"restoration"`
		ReservedAt  time.Time `store:"reservedAt"`
		Revision    int64     `store:"revision"`
	}
	if err := c.Find(
		ctx,
		datastore.And(conds...),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("reservedAt"), datastore.Asc("_id")},
			Projection: []string{"_id", "kind", "outcome", "restoration", "revision", "reservedAt"},
			Limit:      33,
		},
		&rows,
	); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		if !store.ValidID(row.ID) {
			return nil, errInvalid
		}
		item := Item{
			ID: row.ID, Kind: row.Kind, Outcome: row.Outcome, Restoration: row.Restoration,
			ReservedAt: row.ReservedAt.UTC(), Revision: row.Revision,
		}
		if !validReceipt(item) {
			return nil, errInvalid
		}
		items = append(items, item)
	}
	return items, nil
}

// Acknowledge records which revision was reviewed. The original send outcome
// and restoration remain intact. A later proven result supersedes this view.
func (l *Ledger) Acknowledge(ctx context.Context, id string, before time.Time, revision int64) (bool, error) {
	if !store.ValidID(id) || before.IsZero() || revision < 1 {
		return false, errInvalid
	}
	st, err := l.activeStore()
	if err != nil {
		return false, err
	}
	match := datastore.And(
		datastore.Eq("_id", id),
		datastore.Eq("open", true),
		datastore.Eq("revision", revision),
		datastore.Lte("reservedAt", before.UTC()),
	)
	mut := datastore.NewMutation().
		Set("open", false).
		Set("reviewedRevision", revision).
		CurrentTime("reviewedAt", time.Now().UTC()).
		Inc("revision", int64(1))
	result, err := st.Collection(Collection).UpdateOne(ctx, match, mut, false)
	if err != nil {
		return false, err
	}
	return result.Matched == 1, nil
}

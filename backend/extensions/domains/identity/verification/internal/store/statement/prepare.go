package statement

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

var expectedReviewKeys = []string{"open", "reservedAt", "_id"}

func matchesReviewIndex(info datastore.IndexInfo) bool {
	if len(info.Keys) != len(expectedReviewKeys) {
		return false
	}
	for i, raw := range info.Keys {
		field, _, _ := strings.Cut(raw, ":")
		if field != expectedReviewKeys[i] {
			return false
		}
	}
	return true
}

// Prepare verifies that the durable, non-expiring statement collection and its
// review scan index are provisioned before reliable delivery starts.
func (l *Ledger) Prepare(ctx context.Context) error {
	st, err := l.activeStore()
	if err != nil {
		return err
	}
	stats, err := st.Inspect(ctx, Collection)
	if errors.Is(err, datastore.ErrNotFound) {
		return errUnavailable
	}
	if err != nil {
		return err
	}
	for _, idx := range stats.Indexes {
		if strings.HasPrefix(idx.Name, "ttl_") {
			return errors.New("verification delivery statements cannot expire")
		}
	}
	for _, idx := range stats.Indexes {
		if matchesReviewIndex(idx) {
			return nil
		}
	}
	return errors.New("verification delivery statements missing review scan index")
}

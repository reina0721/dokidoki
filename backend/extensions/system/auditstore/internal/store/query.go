package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	defaultQueryPageSize = 50
	maxQueryPageSize     = 500
)

var errReaderUnavailable = errors.New("audit reader unavailable")

type querySource interface {
	query(context.Context, audit.QueryFilter) (audit.QueryPage, error)
}

func normalizePagination(page, pageSize int) (int, int, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultQueryPageSize
	}
	if pageSize > maxQueryPageSize {
		pageSize = maxQueryPageSize
	}
	skip := int64(page-1) * int64(pageSize)
	return page, pageSize, skip
}

func buildQueryFilter(filter audit.QueryFilter) datastore.Filter {
	var preds []datastore.Filter
	if id := strings.TrimSpace(filter.ID); id != "" {
		preds = append(preds, datastore.Eq("eventId", id))
	}
	if corrID := strings.TrimSpace(filter.CorrelationID); corrID != "" {
		preds = append(preds, datastore.Eq("correlationId", corrID))
	}
	if action := strings.TrimSpace(filter.Action); action != "" {
		preds = append(preds, datastore.Eq("action", action))
	}
	if actor := strings.TrimSpace(filter.Actor); actor != "" {
		preds = append(preds, datastore.Eq("actorAccountId", actor))
	}
	if object := strings.TrimSpace(filter.Object); object != "" {
		preds = append(preds, datastore.Eq("object", object))
	}
	if outcome := strings.TrimSpace(filter.Outcome); outcome != "" {
		preds = append(preds, datastore.Eq("outcome", outcome))
	}
	if filter.From != nil {
		preds = append(preds, datastore.Gte("occurredAt", filter.From.UTC()))
	}
	if filter.To != nil {
		preds = append(preds, datastore.Lte("occurredAt", filter.To.UTC()))
	}
	return datastore.And(preds...)
}

// Query implements contracts/infra/audit.Reader for paginated compliance and
// operational queries sorted by occurredAt descending.
func (s *Store) Query(ctx context.Context, filter audit.QueryFilter) (audit.QueryPage, error) {
	if s == nil || !s.Enabled() {
		return audit.QueryPage{}, audit.ErrDisabled
	}
	s.mu.RLock()
	p := s.primary
	s.mu.RUnlock()
	reader, ok := p.(querySource)
	if !ok || reader == nil {
		return audit.QueryPage{}, errReaderUnavailable
	}
	return reader.query(ctx, filter)
}

func (p *datastorePrimary) query(ctx context.Context, filter audit.QueryFilter) (audit.QueryPage, error) {
	if p == nil || p.ds == nil {
		return audit.QueryPage{}, errReaderUnavailable
	}
	_, pageSize, skip := normalizePagination(filter.Page, filter.PageSize)
	q := buildQueryFilter(filter)
	opCtx := p.ds.DetachTx(ctx)
	col := p.ds.Collection(EventsCollection)

	total, err := col.Count(opCtx, q)
	if err != nil {
		return audit.QueryPage{}, err
	}
	if total == 0 || skip >= total {
		return audit.QueryPage{Items: []audit.Fact{}, Total: total}, nil
	}

	var docs []eventDocument
	err = col.Find(opCtx, q, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("occurredAt"),
			datastore.Desc("eventId"),
		},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs)
	if err != nil {
		return audit.QueryPage{}, err
	}
	items := make([]audit.Fact, 0, len(docs))
	for _, doc := range docs {
		items = append(items, doc.toFact())
	}
	return audit.QueryPage{Items: items, Total: total}, nil
}

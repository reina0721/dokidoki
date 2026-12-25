package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
)

// ListAllProposals returns globally paginated wiki edit proposals across all entries (or filtered to one entryID).
func (s *WikiStore) ListAllProposals(ctx context.Context, entryID, status string, page, pageSize int) ([]api.Proposal, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if trimmedEntry := strings.TrimSpace(entryID); trimmedEntry != "" {
		clauses = append(clauses, datastore.Eq("entryId", trimmedEntry))
	}
	if trimmedStatus := strings.ToLower(strings.TrimSpace(status)); trimmedStatus != "" && trimmedStatus != "all" {
		clauses = append(clauses, datastore.Eq("status", trimmedStatus))
	}
	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}

	col := ds.Collection(proposalsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Proposal{}, 0, nil
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	var docs []proposalDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("proposalId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Proposal, 0, len(docs))
	for _, doc := range docs {
		out = append(out, fromProposalDoc(doc))
	}
	return out, total, nil
}

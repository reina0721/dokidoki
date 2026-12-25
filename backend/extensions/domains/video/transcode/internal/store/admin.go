package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
)

// ListAllJobs returns a paginated global list of transcode jobs across all videos
// for admin operations monitoring and failed-job retries.
func (s *Store) ListAllJobs(ctx context.Context, status, videoUUID string, page, pageSize int) ([]api.TranscodeJob, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if stVal := strings.TrimSpace(status); stVal != "" && stVal != "all" {
		clauses = append(clauses, datastore.Eq("status", stVal))
	}
	if v := strings.TrimSpace(videoUUID); v != "" {
		clauses = append(clauses, datastore.Eq("videoUuid", v))
	}
	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}
	col := st.Collection(collectionJobs)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.TranscodeJob{}, 0, nil
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var docs []jobDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("jobId")},
			Skip:  int64((page - 1) * pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.TranscodeJob, 0, len(docs))
	for _, d := range docs {
		out = append(out, toJobAPI(d))
	}
	return out, total, nil
}

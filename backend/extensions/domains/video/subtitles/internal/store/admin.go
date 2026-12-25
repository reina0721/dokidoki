package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
)

// ListAdminSubtitles returns a paginated global directory of active subtitle tracks for moderation patrol.
func (s *Store) ListAdminSubtitles(ctx context.Context, source, videoUUID, query string, contributorUID *int64, page, pageSize int) ([]api.Subtitle, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var conds []datastore.Filter
	if src := strings.ToLower(strings.TrimSpace(source)); src != "" && src != "all" {
		conds = append(conds, datastore.Eq("source", src))
	}
	if vid := strings.TrimSpace(videoUUID); vid != "" {
		conds = append(conds, datastore.Eq("videoUuid", vid))
	}
	if contributorUID != nil && *contributorUID > 0 {
		conds = append(conds, datastore.Eq("contributorUid", *contributorUID))
	}
	if kw := strings.TrimSpace(query); kw != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("label", kw, true),
			datastore.Contains("language", kw, true),
			datastore.Contains("videoUuid", kw, true),
			datastore.Contains("subtitleId", kw, true),
		))
	}
	filter := datastore.And(conds...)
	col := st.Collection(collectionSubtitles)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Subtitle{}, 0, nil
	}
	var docs []subtitleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("subtitleId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Subtitle, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSubtitleAPI(d))
	}
	return out, total, nil
}

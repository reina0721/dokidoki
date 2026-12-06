package store

import (
	_ "embed"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
)

//go:embed seed_partitions.json
var seedPartitionsRaw []byte

// DefaultSeedPartitions returns the built-in two-level channel partition tree seeded
// automatically when channel-partitions is empty.
func DefaultSeedPartitions(nowMillis int64) []api.Partition {
	type seedRow struct {
		Slug        string
		ParentSlug  string
		Level       int
		Titles      map[string]string
		Description string
		Icon        string
		SortOrder   int
		Visible     bool
		AgeRating   string
	}
	var rows []seedRow
	if err := json.Unmarshal(seedPartitionsRaw, &rows); err != nil {
		return nil
	}
	out := make([]api.Partition, 0, len(rows))
	for _, r := range rows {
		out = append(out, api.Partition{
			Slug:        r.Slug,
			ParentSlug:  r.ParentSlug,
			Level:       r.Level,
			Titles:      r.Titles,
			Description: r.Description,
			Icon:        r.Icon,
			SortOrder:   r.SortOrder,
			Visible:     r.Visible,
			AgeRating:   r.AgeRating,
			CreatedAt:   nowMillis,
			UpdatedAt:   nowMillis,
		})
	}
	return out
}

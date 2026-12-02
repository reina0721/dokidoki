package videos

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "videos.active-id", Collection: "videos", Keys: maintenance.Equal("videoId"), Unique: true},
		maintenance.Index{ID: "videos.archive-id", Collection: "removed-videos", Keys: maintenance.Equal("videoId"), Unique: true},
		maintenance.Index{ID: "videos.pending", Collection: "videos", Keys: maintenance.Equal("pendingReview"), Fields: []string{"editDateTime"}},
	)
}

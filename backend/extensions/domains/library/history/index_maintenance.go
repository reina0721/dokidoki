package history

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "history.watch-uuid", Collection: "video-watch-records", Keys: maintenance.Equal("UUID")},
		maintenance.Index{ID: "history.watch-uid", Collection: "video-watch-records", Keys: maintenance.Equal("uid")},
		maintenance.Index{ID: "history.watch-video", Collection: "video-watch-records", Keys: maintenance.Equal("videoId")},
		maintenance.Index{ID: "history.watch-time", Collection: "video-watch-records", Keys: maintenance.Equal("watchDateTime")},
		maintenance.Index{ID: "history.historical-day", Collection: "video-watch-records", Keys: maintenance.Equal("UUID", "videoId", "watchDate"), Unique: true, Legacy: true},
		maintenance.Index{ID: "history.filter", Collection: "browsing-histories", Keys: maintenance.Equal("uid", "category"), Fields: []string{"id", "lastUpdateDateTime"}},
	)
}

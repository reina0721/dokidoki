package votes

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "votes.up-identity", Collection: "video-upvotes", Keys: maintenance.Equal("videoId", "UUID"), Unique: true},
		maintenance.Index{ID: "votes.up-actor", Collection: "video-upvotes", Keys: maintenance.Equal("UUID")},
		maintenance.Index{ID: "votes.up-video", Collection: "video-upvotes", Keys: maintenance.Equal("videoId")},
		maintenance.Index{ID: "votes.down-identity", Collection: "video-downvotes", Keys: maintenance.Equal("videoId", "UUID"), Unique: true},
		maintenance.Index{ID: "votes.down-actor", Collection: "video-downvotes", Keys: maintenance.Equal("UUID")},
		maintenance.Index{ID: "votes.down-video", Collection: "video-downvotes", Keys: maintenance.Equal("videoId")},
	)
}

package comments

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "comments.route", Collection: "video-comments", Keys: maintenance.Equal("commentRoute"), Unique: true, Fields: []string{"voteRevision"}},
		maintenance.Index{ID: "comments.archive-route", Collection: "removed-video-comments", Keys: maintenance.Equal("commentRoute"), Unique: true},
		maintenance.Index{ID: "comments.list", Collection: "video-comments", Keys: []maintenance.Key{{Name: "videoId"}, {Name: "commentIndex", Sort: 1}}},
		maintenance.Index{ID: "comments.up", Collection: "video-comment-upvotes", Keys: maintenance.Equal("commentId", "UUID", "invalidFlag")},
		maintenance.Index{ID: "comments.down", Collection: "video-comment-downvotes", Keys: maintenance.Equal("commentId", "UUID", "invalidFlag")},
	)
}

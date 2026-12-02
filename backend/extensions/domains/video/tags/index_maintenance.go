package tags

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "tags.id", Collection: "video-tags", Keys: maintenance.Equal("tagId"), Unique: true},
		maintenance.Index{ID: "tags.name", Collection: "video-tags", Keys: maintenance.Equal("tagNameList.tagName.name"), Unique: true},
	)
}

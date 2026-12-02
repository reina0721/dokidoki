// Package api describes the two read capabilities owned by video tags.
package api

import "go.mongodb.org/mongo-driver/v2/bson"

// BlockList provides the Mongo join for an individual row in the block list.
type BlockList interface {
	BlockTagLookup() bson.M
}

// IDs on the snapshot boundary use their hexadecimal representation.
type TagName = struct {
	ID                string
	Name              string
	IsDefault         *bool
	IsOriginalTagName *bool
}

type TagLanguage = struct {
	ID      string
	Lang    string
	TagName []TagName
}

type TagSnapshot = struct {
	ID           string
	TagID        int64
	TagNameList  []TagLanguage
	EditDateTime int64
}

// Snapshots fills missing embedded IDs on a private copy of the submitted tag.
type Snapshots interface {
	Snapshot(TagSnapshot) TagSnapshot
}

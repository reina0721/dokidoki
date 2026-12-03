// Package api describes the two read capabilities owned by video tags.
package api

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

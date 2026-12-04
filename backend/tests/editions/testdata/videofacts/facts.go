// Package videofacts describes evidence returned by the private native reader.
package videofacts

type Request struct {
	Op   string
	ID   int64
	View string
}
type State struct {
	Live, Archived, Pending, Dirty                                                                                     bool
	Generation, Attempts, Counter, References, Archives, History, Watch, ArchiveActor, InventoryRevision, ArchivedRefs int64
	Intent, Actor, Anchor, Image, Part, ImageSource, PartSource                                                        string
}

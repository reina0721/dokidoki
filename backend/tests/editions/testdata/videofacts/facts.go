// Package videofacts describes evidence returned by the private native reader.
package videofacts

type Request struct {
	Op      string
	ID      int64
	View    string
	Receipt *ReceiptQuery
}
type ReceiptQuery struct {
	Object, Playback, Version string
	Bytes                     int
}
type State struct {
	Confirmed                                                                                                          int64
	Live, Archived, Pending, Dirty                                                                                     bool
	Generation, Attempts, Counter, References, Archives, History, Watch, ArchiveActor, InventoryRevision, ArchivedRefs int64
	Intent, Actor, Anchor, Image, Part, ImageSource, PartSource                                                        string
}

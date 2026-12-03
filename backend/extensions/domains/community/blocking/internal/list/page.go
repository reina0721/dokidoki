package list

import "encoding/json"
import "context"

type Window = struct {
	Owner, Kind string
	Page, Size  int64
}
type Entry = struct{ ID, Avatar, Created, Tag, Kind, UID, Nickname, Username, Value json.Marshaler }
type Entries = struct {
	Count int64
	Items []Entry
}
type Reader interface {
	Page(context.Context, Window) (Entries, error)
}

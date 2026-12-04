// Package libraryfacts defines the wire format used by independent edition witnesses.
package libraryfacts

type Request struct {
	Op    string
	Paths []string
}
type Vote struct {
	Down                      bool
	UUID                      string
	UID, Video, Voted, Edited int64
	Invalid                   bool
}
type State struct {
	Votes                                                                                             []Vote
	Comments, Removed, Floors, Ballots, Danmaku, Favorites, Histories, Tags, References, Reservations int64
	Avatar, Asset, Anchor, HistoryID                                                                  string
}

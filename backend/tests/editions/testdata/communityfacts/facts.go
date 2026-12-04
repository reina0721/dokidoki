// Package communityfacts defines the protocol of the independent edition witnesses.
package communityfacts

type Request struct {
	Op, Group string
	Paths     []string
}
type State struct {
	Follows, Unfollows, Blocks, Unblocks, Groups, Reservations, References int64
	Members                                                                []string
	Asset, GroupID, Cover                                                  string
}

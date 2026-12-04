// Package communityfacts defines the protocol of the independent edition witnesses.
package communityfacts

import "strconv"

type Request struct {
	Op, Group string
	Paths     []string
}
type State struct {
	Follows, Unfollows, Blocks, Unblocks, Groups, Reservations, References int64
	Members                                                                []string
	Asset, GroupID, Cover                                                  string
}

const CapacityRows = 200

func CapacityValue(i int) string { return "capacity-" + strconv.Itoa(i) }

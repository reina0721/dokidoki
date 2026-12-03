// Package indexstate defines the work and inventory facts consumed by video reconciliation.
package indexstate

import "time"

type Claim = struct {
	ID, Generation int64
	Token          string
	Attempts       int
}
type Stats = struct {
	Waiting, Running, Manual, Clean int64
	OldestWaiting                   time.Time
}
type ManualItem = struct {
	ID       int64
	Attempts int
	Reason   string
}
type Page = struct {
	Source        string
	Examined      int
	Submitted     int
	Invalid       int
	Advanced      bool
	CycleComplete bool
}
type Progress = struct {
	Source     string
	Revision   int64
	AdvancedAt *time.Time
}

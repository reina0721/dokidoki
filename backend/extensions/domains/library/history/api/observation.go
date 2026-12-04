package api

import (
	"context"
	"encoding/json"
	"time"
)

type Observation struct {
	UUID       string
	UID, Video int64
	At         time.Time
}

func (o Observation) Window() (int64, int64) {
	at := o.At
	start := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
	return start.UnixMilli(), start.AddDate(0, 0, 1).UnixMilli()
}

type Writer interface {
	Recorder
	MergeBrowsingHistory(context.Context, string, int64, string, string, *string, int64) (json.RawMessage, error)
	Write(context.Context, Observation) error
	Shared(context.Context, Observation, func() bool) (bool, error)
	Independent(context.Context) bool
}

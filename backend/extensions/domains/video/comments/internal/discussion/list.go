package discussion

import (
	"context"
)

type ListState uint8

const (
	SessionRejected ListState = iota
	ReadFailed
	Listed
)

type Listing struct {
	State ListState
	Rows  []map[string]any
	Count int64
}

func (s Service) Comments(ctx context.Context, id, page, size int64, uuid, token string) Listing {
	if uuid != "" && token != "" {
		ok, err := s.Accounts.ValidSession(ctx, Subject{UUID: uuid}, token)
		if !ok || err != nil {
			return Listing{State: SessionRejected}
		}
	} else {
		uuid, token = "", ""
	}
	rows, count, err := s.Read.Comments(ctx, id, page, size, uuid, token)
	if err != nil {
		return Listing{State: ReadFailed}
	}
	return Listing{State: Listed, Rows: rows, Count: count}
}

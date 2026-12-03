package discussion

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

type ListState uint8

const (
	SessionRejected ListState = iota
	ReadFailed
	Listed
)

type Listing struct {
	State ListState
	Rows  []api.Comment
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
	rows, count, err := s.Read.Page(ctx, id, page, size, uuid, token)
	if err != nil {
		return Listing{State: ReadFailed}
	}
	return Listing{State: Listed, Rows: rows, Count: count}
}

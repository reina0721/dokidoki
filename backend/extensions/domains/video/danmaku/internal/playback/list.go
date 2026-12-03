package playback

import (
	"context"
)

func (s Service) Danmaku(ctx context.Context, id int64, uid int64, hint string) Listing {
	rows, err := s.Read.Danmaku(ctx, id, uid, hint)
	return Listing{Rows: rows, Err: err}
}

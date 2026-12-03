package folders

import "context"

func (s Service) Folders(ctx context.Context, uid int64, token string) Listing {
	if !s.signed(ctx, uid, token) {
		return Listing{Outcome: SessionRejected}
	}
	rows, err := s.Store.ListFavorites(ctx, uid)
	if err != nil {
		return Listing{Outcome: ListFailed}
	}
	return Listing{Outcome: Listed, Folders: rows}
}

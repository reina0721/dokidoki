package history

import (
	"context"
	"unicode/utf16"
)

func (s Service) History(ctx context.Context, uid int64, token, title string) Listing {
	units := 0
	for _, r := range title {
		units += utf16.RuneLen(r)
		if units > 200 {
			return Listing{Outcome: TitleInvalid}
		}
	}
	ok, err := s.Accounts.ValidSession(ctx, Subject{UID: &uid}, token)
	if err != nil || !ok {
		return Listing{Outcome: SessionRejected}
	}
	rows, err := s.Filter.FilterBrowsingHistory(ctx, uid, title)
	if err != nil {
		return Listing{Outcome: ReadFailed}
	}
	return Listing{Outcome: Listed, Entries: rows}
}

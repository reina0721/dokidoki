package read

import "context"

func (v Service) ByAuthor(ctx context.Context, uid int64, uuid, token string) Page {
	state := Visibility{}
	fail := func(err error) Page { return Page{State: AuthorUnavailable, Err: err, Visibility: &state} }
	_, valid, err := v.session(ctx, uuid, token)
	if err != nil {
		return fail(err)
	}
	if valid {
		author, _, _, err := v.Accounts.LookupAccount(ctx, Subject{UID: &uid}, "")
		if err != nil {
			return fail(err)
		}
		state, err = v.visibility(ctx, uuid, author, uid)
		if err != nil {
			return fail(err)
		}
		if state.IsBlocked {
			return Page{State: AuthorBlocked, Visibility: &state}
		}
	}
	rows, err := v.Store.ByAuthor(ctx, uid)
	if err != nil {
		return fail(err)
	}
	return Page{State: AuthorLoaded, Rows: rows, Visibility: &state}
}

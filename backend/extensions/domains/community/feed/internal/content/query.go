package content

import (
	"context"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Source interface {
	Authors(ctx context.Context, owner, group string) ([]string, error)
	Content(ctx context.Context, authors []string, page, size int64) (int64, []map[string]any, error)
}
type Feed struct {
	Store    Source
	Identity Identity
}

type Outcome uint8

const (
	InvalidPage Outcome = iota
	SessionRejected
	AuthorReadFailed
	NoAuthors
	ContentReadFailed
	PageLoaded
)

type Page struct {
	Outcome Outcome
	Grouped bool
	Count   int64
	Rows    []map[string]any
	Cause   error
}

func (s *Feed) Content(ctx context.Context, actor, token, group string, page, size int64) Page {
	if page < 0 || size < 1 || size > 200 {
		return Page{Outcome: InvalidPage}
	}
	ok, err := s.Identity.ValidSession(ctx, Subject{UUID: actor}, token)
	if !ok || err != nil {
		return Page{Outcome: SessionRejected, Cause: err}
	}
	authors, err := s.Store.Authors(ctx, actor, group)
	if err != nil {
		return Page{Outcome: AuthorReadFailed, Grouped: group != "", Cause: err}
	}
	if len(authors) == 0 {
		return Page{Outcome: NoAuthors, Grouped: group != ""}
	}
	count, rows, err := s.Store.Content(ctx, authors, page, size)
	if err != nil {
		return Page{Outcome: ContentReadFailed, Cause: err}
	}
	return Page{Outcome: PageLoaded, Count: count, Rows: rows}
}

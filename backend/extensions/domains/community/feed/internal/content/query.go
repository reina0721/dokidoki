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
type Feed struct {
	Pages     Reader
	Following Following
	Groups    Groups
	Identity  Identity
}

func (s *Feed) authors(ctx context.Context, owner, group string) ([]string, error) {
	if group != "" {
		return s.Groups.GroupAuthors(ctx, owner, group)
	}
	return s.Following.FollowingAuthors(ctx, owner)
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
	Rows    []Card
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
	authors, err := s.authors(ctx, actor, group)
	if err != nil {
		return Page{Outcome: AuthorReadFailed, Grouped: group != "", Cause: err}
	}
	if len(authors) == 0 {
		return Page{Outcome: NoAuthors, Grouped: group != ""}
	}
	result, err := s.Pages.Page(ctx, authors, page, size)
	if err != nil {
		return Page{Outcome: ContentReadFailed, Cause: err}
	}
	return Page{Outcome: PageLoaded, Count: result.Count, Rows: result.Cards}
}

package content

import (
	"context"
	"testing"
)

type sessionCheck struct{ calls int }

func (s *sessionCheck) ValidSession(context.Context, Subject, string) (bool, error) {
	s.calls++
	return false, nil
}

func TestPageValidationAndInvalidSessionPrecedeAuthorReads(t *testing.T) {
	session := &sessionCheck{}
	query := &Feed{Identity: session}
	ctx := t.Context()
	got := query.Content(ctx, "viewer", "session", "", -1, 10)
	if got.Outcome != InvalidPage || session.calls != 0 {
		t.Fatal(got, session.calls)
	}
	got = query.Content(ctx, "viewer", "session", "", 1, 10)
	if got.Outcome != SessionRejected || session.calls != 1 {
		t.Fatal(got, session.calls)
	}
}

type validSession struct{}

func (validSession) ValidSession(context.Context, Subject, string) (bool, error) { return true, nil }

type pages struct {
	authors                 []string
	authorErr, errorReading error
	count                   int64
	rows                    []Card
}

func (p pages) GroupAuthors(context.Context, string, string) ([]string, error) {
	return p.authors, p.authorErr
}
func (p pages) FollowingAuthors(context.Context, string) ([]string, error) {
	return p.authors, p.authorErr
}
func (p pages) Page(context.Context, []string, int64, int64) (ContentPage, error) {
	return ContentPage{Count: p.count, Cards: p.rows}, p.errorReading
}
func TestAuthorSelectionAndContentFailures(t *testing.T) {
	for _, group := range []string{"", "group"} {
		for _, tc := range []struct {
			source pages
			want   Outcome
			cause  error
		}{
			{pages{}, NoAuthors, nil},
			{pages{authorErr: context.Canceled}, AuthorReadFailed, context.Canceled},
			{pages{authors: []string{"one"}, errorReading: context.DeadlineExceeded}, ContentReadFailed, context.DeadlineExceeded},
			{pages{authors: []string{"one"}, count: 4, rows: []Card{}}, PageLoaded, nil},
		} {
			result := (&Feed{Pages: tc.source, Groups: tc.source, Following: tc.source, Identity: validSession{}}).Content(t.Context(), "viewer", "token", group, 1, 10)
			if result.Outcome != tc.want || result.Cause != tc.cause || (tc.want == NoAuthors || tc.want == AuthorReadFailed) && result.Grouped != (group != "") || tc.want == PageLoaded && (result.Count != 4 || result.Rows == nil) {
				t.Fatal(group, result)
			}
		}
	}
}

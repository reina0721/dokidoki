package store

import (
	"context"
	"errors"
	"math"
	"testing"
)

type authorReads struct{ follow, group int }

func (s *authorReads) FollowingAuthors(context.Context, string) ([]string, error) {
	s.follow++
	return nil, nil
}
func (s *authorReads) GroupAuthors(context.Context, string, string) ([]string, error) {
	s.group++
	return nil, errUnknownGroup
}

var errUnknownGroup = errors.New("missing group")

func TestGroupSelectionUsesOnlyItsRequestedSource(t *testing.T) {
	reads := &authorReads{}
	feed := Feed{Following: reads, Groups: reads}
	if _, err := feed.Authors(t.Context(), "actor", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := feed.Authors(t.Context(), "actor", "missing"); !errors.Is(err, errUnknownGroup) || reads.follow != 1 || reads.group != 1 {
		t.Fatal(err, reads)
	}
	if _, err := feedOffset(math.MaxInt64, 2); err == nil {
		t.Fatal("overflow was accepted")
	}
}

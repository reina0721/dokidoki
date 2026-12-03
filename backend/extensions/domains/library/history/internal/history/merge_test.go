package history

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type subject struct {
	uid int64
	err error
}

func (s subject) ProfileAccount(context.Context, Subject, string) (string, int64, error) {
	return "viewer", s.uid, s.err
}
func (s subject) ValidSession(context.Context, Subject, string) (bool, error) {
	return s.err == nil, s.err
}

type validator bool

func (v validator) ValidDTO(any, ...string) bool { return bool(v) }
func TestMergeRejectsInvalidOwnerAndUnresolvableUID(t *testing.T) {
	for _, v := range []struct {
		valid         bool
		cookie, token string
		account       subject
		outcome       Outcome
	}{
		{false, "other", "", subject{}, EntryInvalid}, {true, "other", "", subject{}, OwnerMismatch},
		{true, "viewer", "", subject{}, MissingSession}, {true, "viewer", "signed", subject{err: errors.New("unavailable")}, AccountUnreadable}, {true, "viewer", "signed", subject{}, MissingUID},
	} {
		s := Service{Validation: validator(v.valid), Accounts: v.account}
		got := s.Merge(t.Context(), v.cookie, v.token, HistoryEntry{UUID: "viewer", Category: "video", ID: "7"})
		if got.Entry != nil || got.Outcome != v.outcome {
			t.Fatal(got)
		}
	}
}
func TestTitleLimitPrecedesSession(t *testing.T) {
	s := Service{Accounts: subject{err: errors.New("invalid")}}
	if got := s.History(t.Context(), 7, "", strings.Repeat("🌟", 100)); got.Outcome != SessionRejected {
		t.Fatal(got)
	}
	if got := s.History(t.Context(), 7, "", strings.Repeat("🌟", 100)+"x"); got.Outcome != TitleInvalid {
		t.Fatal(got)
	}
}

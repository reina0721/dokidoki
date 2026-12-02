package read

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"slices"
	"testing"
	"time"
)

type detailPorts struct {
	api.Reader
	calls   []string
	blocked bool
	video   int64
	now     time.Time
}

func (p *detailPorts) Detail(_ context.Context, id int64) (map[string]any, error) {
	p.calls = append(p.calls, "detail")
	p.video = id
	return Row{"uploaderUUID": "owner", "uploaderInfo": map[string]any{"uid": int32(9)}}, nil
}
func (p *detailPorts) LookupAccount(_ context.Context, s Subject, token string) (string, int64, bool, error) {
	p.calls = append(p.calls, "session")
	if s.UUID != "viewer" || token != "current" {
		return "", 0, false, nil
	}
	return "viewer", 3, true, nil
}
func (p *detailPorts) BlockRelations(_ context.Context, viewer, owner string, uid int64) (bool, bool, bool, error) {
	p.calls = append(p.calls, "block")
	if viewer != "viewer" || owner != "owner" || uid != 9 {
		return false, false, false, errors.New("wrong target")
	}
	return p.blocked, true, false, nil
}
func (p *detailPorts) IsFollowing(context.Context, string, string) (bool, error) {
	p.calls = append(p.calls, "follow")
	return true, errors.New("weak following lookup")
}
func (p *detailPorts) RecordWatch(_ context.Context, viewer string, uid, id int64, now time.Time) error {
	p.calls = append(p.calls, "watch")
	p.now = now
	return errors.New("old watchDate index")
}
func (p *detailPorts) RecordHistory(_ context.Context, viewer string, uid, id int64, now time.Time) error {
	p.calls = append(p.calls, "history")
	if !p.now.IsZero() && p.now != now {
		panic("different timestamps within one visit")
	}
	return errors.New("history collision")
}
func (p *detailPorts) Votes(context.Context, int64, string) (Ballot, error) {
	p.calls = append(p.calls, "votes")
	return Ballot{Downvotes: 4, Downvoted: true}, errors.New("one vote query unavailable")
}
func TestDetailStopsAtBlockAndKeepsPartialVotesAndHistoryFailure(t *testing.T) {
	for _, tc := range []struct {
		name, viewer, token string
		id                  int64
		blocked             bool
		want                []string
	}{
		{"anonymous", "", "", 7, false, []string{"detail"}},
		{"expired", "viewer", "old", 7, false, []string{"detail", "session"}},
		{"blocked", "viewer", "current", 7, true, []string{"detail", "session", "block"}},
		{"member", "viewer", "current", 7, false, []string{"detail", "session", "block", "watch", "history", "follow", "votes"}},
		{"zero video", "viewer", "current", 0, false, []string{"detail", "session", "block", "history", "follow", "votes"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &detailPorts{blocked: tc.blocked}
			s := Service{Store: p, Accounts: p, Blocking: p, Following: p, History: p, Votes: p}
			result := s.Detail(t.Context(), tc.id, tc.viewer, tc.token)
			if !result.Success || !slices.Equal(p.calls, tc.want) {
				t.Fatal(result, p.calls)
			}
			if tc.blocked {
				if result.Video != nil || !result.IsBlocked || !result.IsBlockedByOther {
					t.Fatal(result)
				}
				return
			}
			if info := result.Video["uploaderInfo"].(map[string]any); info["isSelf"] != false || info["isFollowing"] != false {
				t.Fatal(info)
			}
			if tc.token == "current" {
				if result.Video["videoDownvoteCount"] != int64(4) || result.Video["userHasDownvoted"] != true || result.Video["videoUpvoteCount"] != int64(0) {
					t.Fatal(result.Video)
				}
			} else if _, exists := result.Video["videoUpvoteCount"]; exists {
				t.Fatal(result.Video)
			}
		})
	}
}

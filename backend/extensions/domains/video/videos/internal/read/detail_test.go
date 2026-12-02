package read

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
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

type visitClock struct {
	now   time.Time
	reads int
}

func (c *visitClock) Now() time.Time { c.reads++; return c.now }

func TestVisitRecordsOneLocalInstant(t *testing.T) {
	loc := time.FixedZone("viewer", -4*60*60)
	clk := &visitClock{now: time.Date(2025, 11, 2, 1, 35, 40, 0, loc)}
	p := &detailPorts{}
	service := Service{Store: p, Accounts: p, Blocking: p, Following: p, History: p, Votes: p, Clock: clk}
	for i := 1; i <= 2; i++ {
		r := service.Detail(t.Context(), 7, "viewer", "current")
		if !r.Success || clk.reads != i || p.now != clk.now {
			t.Fatal("visit did not preserve the supplied local timestamp", p.now, clk.reads)
		}
		clk.now = clk.now.Add(-time.Hour)
	}
	service.Admission = &deniedWatchOrigin{}
	service.Detail(t.Context(), 7, "viewer", "current")
	if clk.reads != 2 {
		t.Fatal("rejected history mutation read the clock")
	}
}

type deniedWatchOrigin struct {
	admission.Policy
	checks int
}

func (p *deniedWatchOrigin) AllowOrigin(_ context.Context, c admission.Class) bool {
	if c != admission.Guarded {
		panic("unexpected video watch origin class")
	}
	p.checks++
	return false
}

func TestDetailDeniesOnlyVerifiedWatchSideEffects(t *testing.T) {
	ports := &detailPorts{}
	origin := &deniedWatchOrigin{}
	s := Service{Store: ports, Accounts: ports, Blocking: ports, Following: ports, History: ports, Votes: ports, Admission: origin}
	r := s.Detail(t.Context(), 7, "viewer", "current")
	if !r.Success || r.Video == nil || origin.checks != 1 || !slices.Equal(ports.calls, []string{"detail", "session", "block", "follow", "votes"}) {
		t.Fatal("rejected history writes must preserve the authorized video read")
	}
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
			ctx := transport.BeginRequest(t.Context(), operation.Info{})
			result := s.Detail(ctx, tc.id, tc.viewer, tc.token)
			want := transport.Succeeded
			if tc.token == "current" && !tc.blocked {
				want = transport.Degraded
			}
			if got, _ := transport.RequestResult(ctx); got != want {
				t.Fatalf("completion = %v, want %v", got, want)
			}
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

package discussion

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"testing"
)

type proof struct {
	Accounts
	calls int
}

func (p *proof) ProfileAccount(_ context.Context, _ Subject, token string) (string, int64, error) {
	p.calls++
	if token != "valid" {
		return "", 0, errors.New("invalid")
	}
	return "viewer", 4, nil
}

type validFields struct{}

func (validFields) ValidDTO(any, ...string) bool { return true }

type refused struct {
	admission.Policy
	calls int
}

func (p *refused) AllowOrigin(_ context.Context, c admission.Class) bool {
	if c != admission.Guarded {
		panic("wrong policy class")
	}
	p.calls++
	return false
}
func TestManualCommentWritesCheckOriginAfterProof(t *testing.T) {
	p := new(proof)
	origin := new(refused)
	s := Service{Accounts: p, Admission: origin, Validation: validFields{}}
	id := float64(2)
	in := Input{ID: "000000000000000000000002", VideoID: &id, Route: "1"}
	for _, token := range []string{"", "expired", "valid"} {
		for _, down := range []bool{false, true} {
			for _, active := range []bool{false, true} {
				if r := s.Vote(t.Context(), 4, token, in, down, active); r.Success || r.Message != "评论投票失败，用户校验未通过" {
					t.Fatal(r)
				}
			}
		}
		if r := s.Remove(t.Context(), 4, token, in, false); r.Success || r.Message != "删除视频评论失败，用户校验未通过" {
			t.Fatal(r)
		}
	}
	if p.calls != 10 || origin.calls != 5 {
		t.Fatal(p.calls, origin.calls)
	}
}

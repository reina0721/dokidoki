package discussion

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"

	"encoding/hex"
	"math"
)

const maxExactInteger = 1<<53 - 1

func (s Service) Vote(ctx context.Context, uid int64, token string, in Input, down, active bool) VoteState {
	if !validCommentID(in.ID) || in.VideoID == nil || *in.VideoID < 1 || *in.VideoID > float64(maxExactInteger) || math.Trunc(*in.VideoID) != *in.VideoID {
		return VoteInvalid
	}
	if token == "" {
		return VoteNoSession
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, token)
	if err != nil {
		return VoteUnverified
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Guarded) {
		return VoteOriginRejected
	}
	changed, err := s.Store.Vote(ctx, int64(*in.VideoID), uid, uuid, in.ID, down, active)
	if err != nil {
		return VoteFailed
	}
	if !changed {
		return VoteUnchanged
	}
	return VoteChanged
}

func validCommentID(id string) bool {
	if len(id) != 24 {
		return false
	}
	var decoded [12]byte
	_, err := hex.Decode(decoded[:], []byte(id))
	return err == nil
}

type VoteState uint8

const (
	VoteInvalid VoteState = iota
	VoteNoSession
	VoteUnverified
	VoteOriginRejected
	VoteFailed
	VoteUnchanged
	VoteChanged
)

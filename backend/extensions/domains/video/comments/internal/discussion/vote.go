package discussion

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"

	"encoding/hex"
	"math"
)

const maxExactInteger = 1<<53 - 1

func (s Service) Vote(ctx context.Context, uid int64, token string, in Input, down, active bool) Result {
	if !validCommentID(in.ID) || in.VideoID == nil || *in.VideoID < 1 || *in.VideoID > float64(maxExactInteger) || math.Trunc(*in.VideoID) != *in.VideoID {
		return Result{Message: "评论投票失败，参数异常"}
	}
	if token == "" {
		return Result{Message: "评论投票失败，用户校验未通过"}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, token)
	if err != nil {
		return Result{Message: "评论投票失败，用户校验未通过"}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Guarded) {
		transport.ReportResult(ctx, transport.BusinessFailure)
		return Result{Message: "评论投票失败，用户校验未通过"}
	}
	changed, err := s.Store.Vote(ctx, int64(*in.VideoID), uid, uuid, in.ID, down, active)
	if err != nil {
		return Result{Message: "评论投票失败，请重试"}
	}
	if !changed {
		return Result{Message: "评论投票状态未改变"}
	}
	return Result{Success: true, Message: "评论投票更新成功"}
}

func validCommentID(id string) bool {
	if len(id) != 24 {
		return false
	}
	var decoded [12]byte
	_, err := hex.Decode(decoded[:], []byte(id))
	return err == nil
}

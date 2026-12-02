package ballot

import (
	"context"
)

type VoteStore interface {
	ChangeVideoVote(context.Context, int64, string, string, bool, bool) (int64, error)
}

type Ballot struct{ Store VoteStore }

func (b Ballot) Change(ctx context.Context, id int64, uuid, token string, down, cancel bool) Result {
	label := "点赞"
	if down {
		label = "点踩"
	}
	action := "视频" + label
	if cancel {
		action = "取消" + action
	}
	count, err := b.Store.ChangeVideoVote(ctx, id, uuid, token, down, cancel)
	if err != nil {
		return Result{Message: action + "失败，" + failureReason(err, label)}
	}
	out := Result{Success: true, Message: action + "成功"}
	if down {
		out.Down = &count
	} else {
		out.Up = &count
	}
	return out
}

type Result struct {
	Success bool
	Message string
	Up      *int64
	Down    *int64
}

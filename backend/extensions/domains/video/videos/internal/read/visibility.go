package read

import (
	"context"
)

type Visibility struct {
	IsBlocked        bool `json:"isBlocked"`
	IsBlockedByOther bool `json:"isBlockedByOther"`
	IsHidden         bool `json:"isHidden"`
}

func (v Service) visibility(ctx context.Context, viewer, author string, uid int64) (Visibility, error) {
	b, o, h, err := v.Blocking.BlockRelations(ctx, viewer, author, uid)
	return Visibility{IsBlocked: b, IsBlockedByOther: o, IsHidden: h}, err
}
func (v Service) isFollowing(ctx context.Context, viewer, author string) bool {
	follows, err := v.Following.IsFollowing(ctx, viewer, author)
	return err == nil && follows
}
func videoBlockMessage(state Visibility) string {
	if state.IsBlockedByOther {
		return "你与该用户已双向屏蔽"
	}
	return "你已屏蔽该用户"
}

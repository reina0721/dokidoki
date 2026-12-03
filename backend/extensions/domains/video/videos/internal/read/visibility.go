package read

import (
	"context"
)

type Visibility struct {
	IsBlocked        bool
	IsBlockedByOther bool
	IsHidden         bool
}

func (v Service) visibility(ctx context.Context, viewer, author string, uid int64) (Visibility, error) {
	b, o, h, err := v.Blocking.BlockRelations(ctx, viewer, author, uid)
	return Visibility{IsBlocked: b, IsBlockedByOther: o, IsHidden: h}, err
}

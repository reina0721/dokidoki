package profile

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"strconv"
)

type References interface {
	Attach(context.Context, string, string, string, string, string) error
}
type AvatarWrite struct {
	Tx         transaction.Transactor
	References References
	Write      func(context.Context, string, int64, Fields) (Fields, error)
}

func (p AvatarWrite) Save(ctx context.Context, uuid string, uid int64, patch Fields) (Fields, error) {
	value, updatesAvatar := patch["avatar"]
	name, _ := value.(string)
	if !updatesAvatar || p.References == nil {
		return p.Write(ctx, uuid, uid, patch)
	}
	var saved Fields
	err := p.Tx.Within(ctx, func(tx context.Context) error {
		var err error
		saved, err = p.Write(tx, uuid, uid, patch)
		if err != nil {
			return err
		}
		return p.References.Attach(tx, strconv.FormatInt(uid, 10), "avatar", "profile/"+uuid, "avatar", name)
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

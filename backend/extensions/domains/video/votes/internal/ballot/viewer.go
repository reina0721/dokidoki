package ballot

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}
type SubjectViewer struct{ Accounts Accounts }

func (v SubjectViewer) ViewerUID(ctx context.Context, uuid string) (int64, error) {
	_, uid, err := v.Accounts.ProfileAccount(ctx, Subject{UUID: uuid}, "")
	if errors.Is(err, transaction.ErrNotFound) {
		return uid, nil
	}
	return uid, err
}

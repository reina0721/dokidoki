package rules

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Pattern interface{ Classify(string) (bool, bool) }
type BlockMutation = api.BlockMutation

var (
	ErrBlockUserMissing = errors.New("account UID missing")
	ErrBlockSession     = errors.New("invalid account session")
)

func AccountLockError(err error) (result error) {
	// Alternate lock providers own both As and AccountLockReason. Keep their
	// original error for transaction processing if either method fails.
	defer func() {
		if recover() != nil {
			result = err
		}
	}()
	var reason interface{ AccountLockReason() string }
	if errors.As(err, &reason) {
		switch reason.AccountLockReason() {
		case "user":
			return ErrBlockUserMissing
		case "session":
			return ErrBlockSession
		}
	}
	return err
}

var (
	ErrBlockSelf = errors.New("block target is owner")

	ErrBlockQuota   = errors.New("block quota reached")
	ErrBlockExists  = errors.New("block already exists")
	ErrBlockMissing = errors.New("block entry missing")
)

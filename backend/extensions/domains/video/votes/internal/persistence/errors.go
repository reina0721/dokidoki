package persistence

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

func lockError(err error) error {
	var why interface{ AccountLockReason() string }
	if errors.As(err, &why) {
		switch why.AccountLockReason() {
		case "user":
			return api.ErrMissingUID
		case "session":
			return api.ErrInvalidSession
		}
	}
	return err
}

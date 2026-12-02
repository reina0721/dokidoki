package persistence

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
)

func lockError(err error) error {
	var why interface{ AccountLockReason() string }
	if errors.As(err, &why) {
		switch why.AccountLockReason() {
		case "user":
			return ballot.ErrMissingUID
		case "session":
			return ballot.ErrInvalidSession
		}
	}
	return err
}

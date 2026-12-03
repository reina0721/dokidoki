package ballot

import (
	"errors"
)

var ErrAbsent = errors.New("video vote is not active")
var ErrExists = errors.New("video vote is already active")
var ErrMissingUID = errors.New("account UID missing")
var ErrInvalidSession = errors.New("invalid account session")

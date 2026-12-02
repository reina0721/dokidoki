package ballot

import (
	"errors"
)

func failureReason(err error, label string) string {
	switch {
	case errors.Is(err, ErrMissingUID):
		return "获取用户 UID 失败"
	case errors.Is(err, ErrInvalidSession):
		return "用户校验未通过"
	case errors.Is(err, ErrAbsent):
		return "用户未" + label
	case errors.Is(err, ErrExists):
		return "用户已" + label
	default:
		return "未知错误"
	}
}

var ErrAbsent = errors.New("video vote is not active")
var ErrExists = errors.New("video vote is already active")
var ErrMissingUID = errors.New("account UID missing")
var ErrInvalidSession = errors.New("invalid account session")

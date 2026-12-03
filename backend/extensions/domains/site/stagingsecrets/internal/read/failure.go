package read

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
)

type Problem string

const (
	Environment Problem = "environment_disabled"
	Unavailable Problem = "reader_unavailable"
	MissingName Problem = "name_missing"
	FetchFailed Problem = "fetch_failed"
	InvalidJSON Problem = "invalid_object"
	Denied      Problem = "access_denied"
)

func (r Problem) Error() string { return string(r) }

type stoppedRead struct{ cause error }

func (stoppedRead) Error() string   { return FetchFailed.Error() }
func (e stoppedRead) Unwrap() error { return e.cause }

func upstreamFailure(err error) error {
	switch {
	case fault.Is(err, context.Canceled):
		return stoppedRead{context.Canceled}
	case fault.Is(err, context.DeadlineExceeded):
		return stoppedRead{context.DeadlineExceeded}
	}
	return FetchFailed
}

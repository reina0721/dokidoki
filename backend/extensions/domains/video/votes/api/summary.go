// Package api defines the vote projection read by video details.
package api

import "context"

type Summary = struct {
	Upvotes, Downvotes int64
	Upvoted, Downvoted bool
}

type Reader interface {
	Votes(ctx context.Context, videoID int64, uuid string) (Summary, error)
}

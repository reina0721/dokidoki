package api

import (
	"context"
	"errors"
)

const (
	DirectionUp   = "up"
	DirectionDown = "down"
)

var (
	ErrVideoNotFound = errors.New("video not found")
	ErrBlocked       = errors.New("voting blocked by video author")
)

type SummaryResult struct {
	VideoUUID  string
	VideoID    int64
	Upvotes    int64
	Downvotes  int64
	ViewerVote string
}

// Summary exposes anonymous and authenticated vote counts to videos via votes.summary@1.
type Summary interface {
	Summary(ctx context.Context, videoUUID, viewerAccountID string) (upvotes, downvotes int64, viewerVote string, err error)
}

type Store interface {
	Summary
	Vote(ctx context.Context, videoRef, accountID string, uid int64, direction string, now int64) (SummaryResult, error)
	RemoveVote(ctx context.Context, videoRef, accountID string) error
}

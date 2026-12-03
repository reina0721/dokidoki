package ballot

import (
	"context"
)

type VoteStore interface {
	ChangeVideoVote(context.Context, int64, string, string, bool, bool) (int64, error)
}

type Ballot struct{ Store VoteStore }

type Direction uint8

const (
	Up Direction = iota
	Down
)

type Action uint8

const (
	Cast Action = iota
	Cancel
)

type Result struct {
	Direction Direction
	Action    Action
	Count     int64
	Err       error
}

func (b Ballot) Change(ctx context.Context, id int64, uuid, token string, direction Direction, action Action) Result {
	count, err := b.Store.ChangeVideoVote(ctx, id, uuid, token, direction == Down, action == Cancel)
	return Result{Direction: direction, Action: action, Count: count, Err: err}
}

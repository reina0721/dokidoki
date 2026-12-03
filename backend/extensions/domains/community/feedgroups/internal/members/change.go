package members

import (
	"context"
	"github.com/google/uuid"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"io"
)

type Store interface {
	Create(context.Context, string, string, string, string, []float64) error
	Members(context.Context, string, string, []float64, bool) (bson.M, error)
}
type Actions struct {
	Store  Store
	Random io.Reader
}

type Action uint8

const (
	Create Action = iota
	Add
	Remove
)

type Input struct {
	ID, Name, Cover string
	IDs             []float64
}
type State uint8

const (
	TooManyIDs State = iota
	UUIDFailed
	InvalidMembers
	GroupMissing
	GroupFull
	WriteFailed
	Applied
)

type Change struct {
	State State
	Group bson.M
	Err   error
}

func (s Actions) Change(ctx context.Context, action Action, owner string, in Input) Change {
	if len(in.IDs) > 50 {
		return Change{State: TooManyIDs}
	}
	var group bson.M
	var err error
	if action == Create {
		id, errID := uuid.NewRandomFromReader(entropy.Reader(s.Random))
		if errID != nil {
			return Change{State: UUIDFailed, Err: errID}
		}
		err = s.Store.Create(ctx, owner, id.String(), in.Name, in.Cover, in.IDs)
	} else {
		group, err = s.Store.Members(ctx, owner, in.ID, in.IDs, action == Remove)
	}
	switch {
	case fault.Is(err, store.ErrGroupMembers):
		return Change{State: InvalidMembers}
	case fault.Is(err, mongo.ErrNoDocuments):
		return Change{State: GroupMissing}
	case fault.Is(err, store.ErrGroupCapacity):
		return Change{State: GroupFull}
	case err != nil:
		return Change{State: WriteFailed, Err: err}
	default:
		return Change{State: Applied, Group: group}
	}
}

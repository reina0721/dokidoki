package playback

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Videos interface {
	PostingAuthor(context.Context, float64) (string, error)
}
type Blocking interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}
type Store interface {
	InsertDanmaku(context.Context, string, int64, Input) error
}
type Reader = api.PageReader
type Service struct {
	Clock    clock.Source
	Store    Store
	Read     Reader
	Accounts Accounts
	Videos   Videos
	Blocking Blocking
}

func (s Service) mayPost(ctx context.Context, id float64, actor string) (int64, PostState) {
	_, uid, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: actor}, "")
	if err != nil || uid <= 0 {
		return 0, ActorUnavailable
	}
	author, err := s.Videos.PostingAuthor(ctx, id)
	if err != nil {
		return 0, VideoUnavailable
	}
	_, authorUID, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: author}, "")
	if err != nil || authorUID <= 0 {
		return 0, AuthorUnavailable
	}
	blocked, byOther, _, err := s.Blocking.BlockRelations(ctx, actor, author, authorUID)
	switch {
	case err != nil:
		return 0, RelationUnavailable
	case byOther:
		return 0, BlockedByAuthor
	case blocked:
		return 0, AuthorBlocked
	}
	return uid, MayPost
}

type Input struct {
	Edited   int64 `json:"-"`
	VideoID  *float64
	Time     *float64
	Text     string
	Color    string
	FontSize string
	Mode     string
	Rainbow  *bool
}
type PostState uint8

const (
	MayPost PostState = iota
	ActorUnavailable
	VideoUnavailable
	AuthorUnavailable
	RelationUnavailable
	BlockedByAuthor
	AuthorBlocked
	InsertFailed
	Sent
)

type Emission struct {
	State PostState
	Input Input
}
type Listing struct {
	Rows []api.Message
	Err  error
}

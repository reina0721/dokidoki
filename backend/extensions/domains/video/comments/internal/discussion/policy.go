package discussion

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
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
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Store interface {
	CreateComment(context.Context, string, int64, float64, string) (map[string]any, error)
	RemoveComment(context.Context, string, int64, float64, string, bool) error
	Vote(context.Context, int64, int64, string, string, bool, bool) (bool, error)
}
type Reader interface {
	Comments(context.Context, int64, int64, int64, string, string) ([]map[string]any, int64, error)
}
type Service struct {
	Admission  admission.Policy
	Store      Store
	Read       Reader
	Accounts   Accounts
	Videos     Videos
	Blocking   Blocking
	Validation Validator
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

type Validator interface{ ValidDTO(any, ...string) bool }
type Input struct {
	VideoID *float64 `validate:"required"`
	Text    string   `validate:"required"`
	ID      string
	Route   string `validate:"required"`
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
	SenderUnresolved
)

type Emission struct {
	State   PostState
	Comment map[string]any
}

package discussion

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
)

func (s Service) Remove(ctx context.Context, uid int64, token string, in Input, admin bool) Removal {

	if !s.Validation.ValidDTO(in, "VideoID", "Route") {
		return Removal{State: RemoveInvalid, AsAdmin: admin}
	}
	if token == "" {
		return Removal{State: RemoveNoSession, AsAdmin: admin}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, token)
	if err != nil {
		return Removal{State: RemoveUnverified, AsAdmin: admin}
	}
	if !admin && !admission.AllowOrigin(ctx, s.Admission, admission.Guarded) {
		return Removal{State: RemoveOriginRejected, AsAdmin: admin}
	}
	err = s.Store.RemoveComment(ctx, uuid, uid, *in.VideoID, in.Route, admin)
	if errors.Is(err, ErrCommentOwner) {
		return Removal{State: NotOwner, AsAdmin: admin}
	}
	if errors.Is(err, ErrCommentNotFound) {
		return Removal{State: MissingComment, AsAdmin: admin}
	}
	if err != nil {
		return Removal{State: ArchiveFailed, AsAdmin: admin}
	}
	return Removal{State: Removed, AsAdmin: admin}
}

var ErrCommentOwner = errors.New("comment belongs to another user")
var ErrCommentNotFound = errors.New("comment not found")

type RemovalState uint8

const (
	RemoveInvalid RemovalState = iota
	RemoveNoSession
	RemoveUnverified
	RemoveOriginRejected
	NotOwner
	MissingComment
	ArchiveFailed
	Removed
)

type Removal struct {
	State   RemovalState
	AsAdmin bool
}

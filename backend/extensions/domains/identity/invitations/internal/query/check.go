package query

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Subject = struct {
	UUID string
	UID  *int64
}

type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Accounts struct {
	Store    *store.Store
	Identity Identity
}

type Availability uint8

const (
	InvalidCode Availability = iota
	CheckFailed
	Unavailable
	Available
)

func (s *Accounts) CheckInvitation(ctx context.Context, code string) (Availability, error) {
	if !store.Format.MatchString(code) {
		return InvalidCode, nil
	}
	invite, err := s.Store.Invitation(ctx, code)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return CheckFailed, err
	}
	if err != nil || invite.Disabled || invite.Assignee != nil {
		return Unavailable, nil
	}
	return Available, nil
}

package api

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
)

type Invitation struct {
	Version      int
	CreatorUUID  string
	CreatorUID   int64
	Code         string
	Generated    int64
	Pending      bool
	Disabled     bool
	Assignee     *int64
	AssigneeUUID string
	Used         *int64
	Created      int64
	Edited       int64
}

type InvitationListItem struct {
	// ID retains the opaque scalar or ordered compound key of historical rows.
	// Nil means that the record had no key.
	ID         []byte
	CreatorUID int64
	Code       string
	Generated  int64
	Pending    bool
	Assignee   *int64
	Used       *int64
}

var format = regexp.MustCompile("^KIRA-[A-Z0-9]{4}-[A-Z0-9]{4}$")

func ValidCode(code string) bool { return format.MatchString(code) }

var (
	ErrOriginDenied       = errors.New("invitation origin denied")
	ErrNewAccountCooldown = errors.New("account too new")
	ErrInvitationCooldown = errors.New("recent invitation")
	ErrNotFound           = errors.New("invitation or issuer absent")
	ErrCodeTaken          = errors.New("invitation code already issued")
)

type Repository interface {
	Invitation(context.Context, string) (Invitation, error)
	MyInvitations(context.Context, int64) ([]InvitationListItem, error)
	CreateInvitation(context.Context, int64, string, string, int64, func() bool) (Invitation, error)
}

// Records contains the operations on invitations used by issuance, registration
// and the profile read model. Identity locking belongs to the account owner.
type Records interface {
	Invitation(context.Context, string) (Invitation, error)
	MyInvitations(context.Context, int64) ([]InvitationListItem, error)
	IssuedSince(context.Context, int64, int64) (bool, error)
	InsertInvitation(context.Context, Invitation) error
	Claim(context.Context, string, int64, string, int64) (bool, error)
}
type ProfileLinks interface {
	ProfileInvitationSourceV1() string
	ProfileInvitationCodes(context.Context, []string) (map[string][]json.RawMessage, error)
}

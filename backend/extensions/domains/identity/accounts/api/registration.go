package api

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
)

// RegistrationInput and RegistrationResult belong to the registration use case.
// The HTTP owner maps the incoming and outgoing wire formats separately.
type RegistrationInput struct {
	Email, Username, VerificationCode, PasswordHash, InvitationCode string  `json:"-"`
	PasswordHint, Nickname                                          *string `json:"-"`
}

// RegistrationState identifies the decision reached by the registration owner.
type RegistrationState uint8

const (
	RegistrationUnknown RegistrationState = iota
	AccountRegistered
	RegistrationInvalid
	RegistrationOriginDenied
	RegistrationBusy
	InvitationCheckFailed
	InvitationUnavailable
	RegistrationEmailTaken
	RegistrationEmailCheckFailed
	HashReservationFailed
	RegistrationProofFailed
	RegistrationHashFailed
	AccountIDFailed
	SessionCredentialsFailed
	RegistrationPersistFailed
)

type RegistrationResult struct {
	State       RegistrationState
	Disposition fault.Kind `json:"-"`
	Cause       error      `json:"-"`
	UUID        string
	UID         *int64
	Token       string `json:"-"`
}

type Registration interface {
	Register(context.Context, RegistrationInput) RegistrationResult
}

package api

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
)

// RegistrationInput and RegistrationResult belong to the registration use case.
// The HTTP owner maps the incoming and outgoing wire formats separately.
type RegistrationInput struct {
	Email, Username, VerificationCode, Password, InvitationCode, QuizPassToken, UserAgent string      `json:"-"`
	TokenDelivery, ClientPlatform                                                         string      `json:"-"`
	PasswordHint, Nickname                                                                *string     `json:"-"`
	SessionMeta                                                                           SessionMeta `json:"-"`
}

// SetupInput carries first-run administrator initialization parameters.
type SetupInput struct {
	Email, Username, Password, UserAgent string      `json:"-"`
	Nickname                             *string     `json:"-"`
	SessionMeta                          SessionMeta `json:"-"`
}

// AdminCreateInput carries administrator-provisioned account creation parameters.
type AdminCreateInput struct {
	Email, Username, Password string   `json:"-"`
	Nickname                  *string  `json:"-"`
	Roles                     []string `json:"-"`
}

// RegistrationState identifies the decision reached by the registration owner.
type RegistrationState uint8

const (
	RegistrationUnknown RegistrationState = iota
	AccountRegistered
	RegistrationInvalid
	RegistrationPasswordTooLong
	RegistrationOriginDenied
	RegistrationBusy
	InvitationCheckFailed
	InvitationUnavailable
	QuizPassUnavailable
	RegistrationEmailTaken
	RegistrationUsernameTaken
	RegistrationEmailCheckFailed
	HashReservationFailed
	RegistrationProofFailed
	RegistrationHashFailed
	AccountIDFailed
	SessionCredentialsFailed
	RegistrationPersistFailed
	SetupAlreadyInitialized
)

type RegistrationResult struct {
	State             RegistrationState
	Disposition       fault.Kind `json:"-"`
	Cause             error      `json:"-"`
	RetryAfterSeconds int        `json:"-"`
	AccountID         string
	UID               *int64
	SessionID         string
	Bearer            bool   `json:"-"`
	Token             string `json:"-"`
	ExpiresAt         int64
	RefreshToken      string `json:"-"`
	RefreshExpiresAt  int64
}

type Registration interface {
	Register(context.Context, RegistrationInput) RegistrationResult
}

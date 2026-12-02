package api

import "context"

// RegistrationInput and RegistrationResult belong to the registration use case.
// The HTTP owner maps the incoming and outgoing wire formats separately.
type RegistrationInput struct {
	Email, Username, VerificationCode, PasswordHash, InvitationCode string  `json:"-"`
	PasswordHint, Nickname                                          *string `json:"-"`
}

type RegistrationResult struct {
	Success bool
	Message string
	UUID    string
	UID     *int64
	Token   string `json:"-"`
}

type Registration interface {
	Register(context.Context, RegistrationInput) RegistrationResult
}

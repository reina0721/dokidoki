// Package signin contains the account login command and its decisions.
package signin

type Input struct {
	Email, Password, OTP, Code, UserAgent string `json:"-"`
}

type Decision uint8

const (
	Unknown Decision = iota
	Authenticated
	InvalidInput
	PasswordTooLong
	OriginDenied
	CapacityDenied
	AccountMissing
	AccountReadFailed
	CredentialsIncomplete
	PasswordMismatch
	PasswordCheckFailed
	TOTPRequired
	TOTPFailed
	EmailCodeRequired
	EmailCodeMalformed
	EmailProofFailed
	AccountBanned
	SessionCreateFailed
)

type Result struct {
	Decision          Decision
	Cause             error `json:"-"`
	RetryAfterSeconds int   `json:"-"`
	BannedUntil       *int64
	Email             string
	PasswordHint      *string `json:"-"`
	Factor            string
	UID               *int64
	AccountID         string
	SessionID         string
	Token             string `json:"-"`
	ExpiresAt         int64
}

// Package signin contains the account login command and its decisions.
package signin

type Input struct {
	Email, PasswordHash, OTP, Code string `json:"-"`
}

type Decision uint8

const (
	Unknown Decision = iota
	Authenticated
	InvalidInput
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
)

type Result struct {
	Decision     Decision
	Cause        error `json:"-"`
	Email        string
	PasswordHint *string `json:"-"`
	Factor       string
	UID          *int64
	UUID         string
	Token, Hint  string `json:"-"`
}

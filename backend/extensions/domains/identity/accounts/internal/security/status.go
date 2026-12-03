package security

type SessionState uint8

const (
	UnknownSession SessionState = iota
	InvalidEmail
	EmailPresent
	EmailAbsent
	EmailReadFailed
	SessionActive
	TokenMissing
	InvalidSession
	SessionCheckFailed
	LogoutDenied
	LogoutRandomFailed
	LogoutWriteFailed
	LoggedOut
)

type SessionResult struct {
	State    SessionState
	Cause    error `json:"-"`
	HasToken bool
}

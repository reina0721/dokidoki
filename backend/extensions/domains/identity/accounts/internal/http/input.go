package http

type Registration struct {
	Email            string  `json:"email"`
	VerificationCode string  `json:"verificationCode"`
	PasswordHash     string  `json:"passwordHash"`
	PasswordHint     *string `json:"passwordHint"`
	InvitationCode   string  `json:"invitationCode"`
	Username         string  `json:"username"`
	Nickname         *string `json:"userNickname"`
}

type Login struct {
	Email        string `json:"email"`
	PasswordHash string `json:"passwordHash"`
	OTP          string `json:"clientOtp"`
	Code         string `json:"verificationCode"`
}

type EmailChange struct {
	Old          string `json:"oldEmail"`
	New          string `json:"newEmail"`
	PasswordHash string `json:"passwordHash"`
	OldCode      string `json:"changeEmailVerificationCode"`
	NewCode      string `json:"changeEmailNewEmailVerificationCode"`
}

type PasswordChange struct {
	Old  string `json:"oldPasswordHash"`
	New  string `json:"newPasswordHash"`
	Code string `json:"verificationCode"`
}

type PasswordRecovery struct {
	Email string `json:"email"`
	New   string `json:"newPasswordHash"`
	Code  string `json:"verificationCode"`
}

package http

type RegisterRequest struct {
	Email            string  `json:"email"`
	VerificationCode string  `json:"verificationCode"`
	Password         string  `json:"password"`
	PasswordHint     *string `json:"passwordHint,omitempty"`
	InvitationCode   string  `json:"invitationCode"`
	Username         string  `json:"username"`
	Nickname         *string `json:"nickname,omitempty"`
}

type LoginRequest struct {
	Email            string `json:"email"`
	Password         string `json:"password"`
	TOTPCode         string `json:"totpCode,omitempty"`
	VerificationCode string `json:"verificationCode,omitempty"`
}

type ChangeEmailRequest struct {
	OldEmail            string `json:"oldEmail"`
	NewEmail            string `json:"newEmail"`
	Password            string `json:"password"`
	OldVerificationCode string `json:"oldVerificationCode"`
	NewVerificationCode string `json:"newVerificationCode"`
}

type ChangePasswordRequest struct {
	OldPassword      string `json:"oldPassword"`
	NewPassword      string `json:"newPassword"`
	VerificationCode string `json:"verificationCode"`
}

type PasswordResetRequest struct {
	Email            string `json:"email"`
	NewPassword      string `json:"newPassword"`
	VerificationCode string `json:"verificationCode"`
}

type SetRestrictionRequest struct {
	State           string  `json:"state"`
	Until           *string `json:"until,omitempty"`
	DurationSeconds *int64  `json:"durationSeconds,omitempty"`
	Reason          string  `json:"reason,omitempty"`
}

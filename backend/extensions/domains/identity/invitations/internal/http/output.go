package http

type Reply struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	Cooling    *bool  `json:"isCoolingDown,omitempty"`
	Available  *bool  `json:"isAvailableInvitationCode,omitempty"`
	Invitation any    `json:"invitationCodeResult,omitempty"`
	User       any    `json:"userInfoResult,omitempty"`
}

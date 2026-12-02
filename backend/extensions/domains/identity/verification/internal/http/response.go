package factorhttp

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

// Report records the disposition selected by the completed verification use case.
func Report(ctx context.Context, success bool, outcome transport.Result) {
	if success {
		outcome = transport.Succeeded
	}
	transport.ReportResult(ctx, outcome)
}

type FactorResponse struct {
	Success      bool          `json:"success"`
	Message      string        `json:"message"`
	IsExists     *bool         `json:"isExists,omitempty"`
	ExistingType string        `json:"existsAuthenticatorType,omitempty"`
	Have2FA      *bool         `json:"have2FA,omitempty"`
	Type         string        `json:"type,omitempty"`
	Created      *int64        `json:"totpCreationDateTime,omitempty"`
	Result       *FactorResult `json:"result,omitempty"`
}
type FactorResult struct {
	OTPAuth    string   `json:"otpAuth,omitempty"`
	Backup     []string `json:"backupCode,omitempty"`
	Recovery   string   `json:"recoveryCode,omitempty"`
	Email      string   `json:"email,omitempty"`
	EmailLower string   `json:"emailLowerCase,omitempty"`
}
type SendCodeResponse struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	Other       *bool  `json:"isUsingOtherVerificationMethodOtherThanEmail,omitempty"`
	Cooling     bool   `json:"isCoolingDown"`
	MaxSends    bool   `json:"isMaxDailyCreateAttempts"`
	MaxAttempts bool   `json:"isMaxDailyVerifierAttempts"`
}

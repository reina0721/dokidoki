package action

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
)

type Input struct {
	Language     maillocale.Choice
	UUID         string
	Token        string
	Email        string
	Purpose      string
	Locale       string
	Template     *string
	OTP          string
	OTPAuth      string
	PasswordHash string
	Code         string
}

type FactorCode uint8

const (
	UnknownFactor FactorCode = iota
	CreateSession
	CreateOriginDenied
	AlreadyEnabled
	DeviceLookupFailed
	StoredDeviceEnabled
	KeyGenerationFailed
	PendingWriteFailed
	EmailMissing
	EmailWriteFailed
	Created
	ConfirmSession
	ConfirmOriginDenied
	ConfirmInvalid
	ConfirmProofFailed
	RecoveryGenerationFailed
	ConfirmWriteFailed
	Confirmed
	DisableInvalid
	DisableOriginDenied
	DisableSession
	FactorMismatch
	PasswordMismatch
	DisableProofFailed
	DisableTOTPWriteFailed
	DisableEmailWriteFailed
	TOTPDisabled
	EmailDisabled
)

type MethodData struct {
	OTPAuth                     string
	Backup                      []string
	Recovery, Email, EmailLower string
}
type Factor struct {
	Code         FactorCode
	Disposition  fault.Kind
	Cause        error
	ExistingType string
	Data         *MethodData
}

func (r Factor) Applied() bool {
	return r.Code == Created || r.Code == Confirmed || r.Code == EmailDisabled || r.Code == TOTPDisabled
}

type SendCode uint8

const (
	UnknownSend SendCode = iota
	InvalidSend
	SendOriginDenied
	MailSessionFailed
	OtherFactor
	MailAccountIncomplete
	SendBusy
	CodeGenerationFailed
	TemplateFailed
	MailerMissing
	ReservationFailed
	AttemptsExceeded
	SendsExceeded
	Cooldown
	InvalidReservation
	DeliveryFailed
	RestoreFailed
	Sent
)

type Delivery struct {
	Code                           SendCode
	Disposition                    fault.Kind
	Cause                          error
	Cooling, MaxSends, MaxAttempts bool
}

func (r Delivery) Applied() bool { return r.Code == Sent }

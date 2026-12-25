package http

import "time"

type VerifyRealnameRequest struct {
	FullName       string `json:"fullName"`
	DocumentType   string `json:"documentType"`
	DocumentNumber string `json:"documentNumber"`
}

type RealnameVerificationData struct {
	Verified       bool   `json:"verified"`
	Adult          bool   `json:"adult"`
	BirthYearMonth string `json:"birthYearMonth,omitempty"`
	MaskedName     string `json:"maskedName,omitempty"`
	MaskedDocument string `json:"maskedDocument,omitempty"`
	VerifiedAt     string `json:"verifiedAt,omitempty"`
}

type UpdateYouthModeRequest struct {
	Enabled           bool   `json:"enabled"`
	Pin               string `json:"pin"`
	NewPin            string `json:"newPin,omitempty"`
	CurfewStartHour   *int   `json:"curfewStartHour,omitempty"`
	CurfewEndHour     *int   `json:"curfewEndHour,omitempty"`
	DailyLimitMinutes *int   `json:"dailyLimitMinutes,omitempty"`
	Timezone          string `json:"timezone,omitempty"`
}

type HeartbeatRequest struct {
	DeltaSeconds int `json:"deltaSeconds"`
}

type ExtendYouthModeRequest struct {
	Pin           string `json:"pin"`
	ExtendMinutes int    `json:"extendMinutes"`
}

type YouthModeData struct {
	Enabled           bool   `json:"enabled"`
	CurfewStartHour   int    `json:"curfewStartHour"`
	CurfewEndHour     int    `json:"curfewEndHour"`
	DailyLimitMinutes int    `json:"dailyLimitMinutes"`
	UsedSecondsToday  int    `json:"usedSecondsToday"`
	RemainingSeconds  int    `json:"remainingSeconds"`
	Timezone          string `json:"timezone"`
	ExtendedUntil     string `json:"extendedUntil,omitempty"`
	Locked            bool   `json:"locked"`
	LockReason        string `json:"lockReason,omitempty"`
}

type AdminComplianceData struct {
	AccountID string                   `json:"accountId"`
	UID       int64                    `json:"uid"`
	Realname  RealnameVerificationData `json:"realname"`
	YouthMode YouthModeData            `json:"youthMode"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

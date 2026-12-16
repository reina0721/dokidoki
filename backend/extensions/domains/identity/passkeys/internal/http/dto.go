package httpapi

import (
	"encoding/json"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
)

type beginCeremonyResponse struct {
	ChallengeID string          `json:"challengeId"`
	PublicKey   json.RawMessage `json:"publicKey"`
	ExpiresAt   string          `json:"expiresAt"`
}

type registerFinishRequest struct {
	ChallengeID string          `json:"challengeId"`
	Label       string          `json:"label,omitempty"`
	Credential  json.RawMessage `json:"credential"`
}

type renamePasskeyRequest struct {
	Label string `json:"label"`
}

type loginBeginRequest struct {
	Identifier string `json:"identifier,omitempty"`
}

type loginFinishRequest struct {
	ChallengeID        string          `json:"challengeId"`
	Credential         json.RawMessage `json:"credential"`
	CancelDeactivation bool            `json:"cancelDeactivation,omitempty"`
	DeviceFingerprint  string          `json:"deviceFingerprint,omitempty"`
	TokenDelivery      string          `json:"tokenDelivery,omitempty"`
}

type elevateFinishRequest struct {
	ChallengeID       string          `json:"challengeId"`
	Credential        json.RawMessage `json:"credential"`
	DeviceFingerprint string          `json:"deviceFingerprint,omitempty"`
}

type passkeyItemDTO struct {
	CredentialID    string   `json:"credentialId"`
	Label           string   `json:"label"`
	AAGUID          string   `json:"aaguid,omitempty"`
	AttestationType string   `json:"attestationType,omitempty"`
	Transports      []string `json:"transports"`
	BackupEligible  bool     `json:"backupEligible"`
	BackupState     bool     `json:"backupState"`
	UserVerified    bool     `json:"userVerified"`
	CloneWarning    bool     `json:"cloneWarning"`
	CreatedAt       string   `json:"createdAt"`
	LastUsedAt      *string  `json:"lastUsedAt,omitempty"`
}

type passkeyListResponse struct {
	Items []passkeyItemDTO `json:"items"`
}

type authSessionData struct {
	AccountID        string `json:"accountId"`
	UID              int64  `json:"uid"`
	SessionID        string `json:"sessionId"`
	Factor           string `json:"factor"`
	AccessToken      string `json:"accessToken,omitempty"`
	RefreshToken     string `json:"refreshToken,omitempty"`
	ExpiresAt        string `json:"expiresAt"`
	RefreshExpiresAt string `json:"refreshExpiresAt,omitempty"`
	CredentialID     string `json:"credentialId"`
}

type elevatedSessionData struct {
	AccountID    string `json:"accountId"`
	UID          int64  `json:"uid"`
	SessionID    string `json:"sessionId"`
	BearerToken  string `json:"bearerToken"`
	Factor       string `json:"factor"`
	ExpiresAt    string `json:"expiresAt"`
	TTLSeconds   int64  `json:"ttlSeconds"`
	CredentialID string `json:"credentialId"`
}

func formatRFC3339Millis(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toPasskeyItemDTO(rec api.CredentialRecord) passkeyItemDTO {
	transports := rec.Transports
	if transports == nil {
		transports = []string{}
	}
	var lastUsed *string
	if rec.LastUsedAt > 0 {
		formatted := formatRFC3339Millis(rec.LastUsedAt)
		lastUsed = &formatted
	}
	return passkeyItemDTO{
		CredentialID:    rec.CredentialID,
		Label:           rec.Label,
		AAGUID:          rec.AAGUID,
		AttestationType: rec.AttestationType,
		Transports:      transports,
		BackupEligible:  rec.BackupEligible,
		BackupState:     rec.BackupState,
		UserVerified:    rec.UserVerified,
		CloneWarning:    rec.CloneWarning,
		CreatedAt:       formatRFC3339Millis(rec.CreatedAt),
		LastUsedAt:      lastUsed,
	}
}

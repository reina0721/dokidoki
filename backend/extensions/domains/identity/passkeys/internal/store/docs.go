package store

import (
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
)

type credentialDoc struct {
	CredentialID      string   `store:"credentialId"`
	AccountID         string   `store:"accountId"`
	RawID             []byte   `store:"rawId"`
	PublicKey         []byte   `store:"publicKey"`
	AttestationType   string   `store:"attestationType"`
	AttestationFormat string   `store:"attestationFormat,omitempty"`
	Transports        []string `store:"transports"`
	AAGUID            string   `store:"aaguid"`
	SignCount         uint32   `store:"signCount"`
	CloneWarning      bool     `store:"cloneWarning"`
	BackupEligible    bool     `store:"backupEligible"`
	BackupState       bool     `store:"backupState"`
	UserPresent       bool     `store:"userPresent"`
	UserVerified      bool     `store:"userVerified"`
	Label             string   `store:"label"`
	CreatedAt         int64    `store:"createdAt"`
	LastUsedAt        int64    `store:"lastUsedAt"`
}

func toCredentialDoc(rec api.CredentialRecord) credentialDoc {
	transports := slices.Clone(rec.Transports)
	if transports == nil {
		transports = []string{}
	}
	return credentialDoc{
		CredentialID:      rec.CredentialID,
		AccountID:         rec.AccountID,
		RawID:             slices.Clone(rec.RawID),
		PublicKey:         slices.Clone(rec.PublicKey),
		AttestationType:   rec.AttestationType,
		AttestationFormat: rec.AttestationFormat,
		Transports:        transports,
		AAGUID:            rec.AAGUID,
		SignCount:         rec.SignCount,
		CloneWarning:      rec.CloneWarning,
		BackupEligible:    rec.BackupEligible,
		BackupState:       rec.BackupState,
		UserPresent:       rec.UserPresent,
		UserVerified:      rec.UserVerified,
		Label:             rec.Label,
		CreatedAt:         rec.CreatedAt,
		LastUsedAt:        rec.LastUsedAt,
	}
}

func (d credentialDoc) toAPI() api.CredentialRecord {
	transports := slices.Clone(d.Transports)
	if transports == nil {
		transports = []string{}
	}
	return api.CredentialRecord{
		CredentialID:      d.CredentialID,
		AccountID:         d.AccountID,
		RawID:             slices.Clone(d.RawID),
		PublicKey:         slices.Clone(d.PublicKey),
		AttestationType:   d.AttestationType,
		AttestationFormat: d.AttestationFormat,
		Transports:        transports,
		AAGUID:            d.AAGUID,
		SignCount:         d.SignCount,
		CloneWarning:      d.CloneWarning,
		BackupEligible:    d.BackupEligible,
		BackupState:       d.BackupState,
		UserPresent:       d.UserPresent,
		UserVerified:      d.UserVerified,
		Label:             d.Label,
		CreatedAt:         d.CreatedAt,
		LastUsedAt:        d.LastUsedAt,
	}
}

type challengeDoc struct {
	ChallengeID     string    `store:"challengeId"`
	Kind            string    `store:"kind"`
	AccountID       string    `store:"accountId"`
	SessionDataJSON string    `store:"sessionDataJSON"`
	ExpiresAt       time.Time `store:"expiresAt"`
	Used            bool      `store:"used"`
	CreatedAt       int64     `store:"createdAt"`
}

func (d challengeDoc) toAPI() api.ChallengeRecord {
	return api.ChallengeRecord{
		ChallengeID:     d.ChallengeID,
		Kind:            d.Kind,
		AccountID:       d.AccountID,
		SessionDataJSON: d.SessionDataJSON,
		ExpiresAt:       d.ExpiresAt.UTC(),
		Used:            d.Used,
		CreatedAt:       d.CreatedAt,
	}
}

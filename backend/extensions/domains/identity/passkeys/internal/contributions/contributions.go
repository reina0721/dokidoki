// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.passkeys without exposing raw credential bytes or public keys.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "passkeys".
// Only safe passkey metadata is exported; rawId and publicKey bytes are never included.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "passkeys",
		Filename: "passkeys-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"passkeys":[]}`), nil
			}
			records, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(records))
			for _, rec := range records {
				transports := rec.Transports
				if transports == nil {
					transports = []string{}
				}
				entry := map[string]any{
					"credentialId":    rec.CredentialID,
					"label":           rec.Label,
					"aaguid":          rec.AAGUID,
					"attestationType": rec.AttestationType,
					"transports":      transports,
					"backupEligible":  rec.BackupEligible,
					"backupState":     rec.BackupState,
					"userVerified":    rec.UserVerified,
					"cloneWarning":    rec.CloneWarning,
					"createdAt":       rec.CreatedAt,
				}
				if rec.LastUsedAt > 0 {
					entry["lastUsedAt"] = rec.LastUsedAt
				}
				items = append(items, entry)
			}
			return json.MarshalIndent(map[string]any{"passkeys": items}, "", "  ")
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "passkeys".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "passkeys",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

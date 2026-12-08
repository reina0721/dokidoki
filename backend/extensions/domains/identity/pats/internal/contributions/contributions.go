// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.pats without exposing secret token hashes.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/config"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "pats".
// Only safe token metadata is exported; token hashes and raw secrets are never included.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "pats",
		Filename: "pats-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"tokens":[]}`), nil
			}
			records, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(records))
			for _, rec := range records {
				entry := map[string]any{
					"id":          rec.TokenID,
					"name":        rec.Name,
					"tokenPrefix": rec.TokenPrefix,
					"scopes":      rec.Scopes,
					"expiresAt":   rec.ExpiresAt,
					"createdAt":   rec.CreatedAt,
				}
				if rec.LastUsedAt != nil {
					entry["lastUsedAt"] = *rec.LastUsedAt
				}
				if rec.RevokedAt != nil {
					entry["revokedAt"] = *rec.RevokedAt
				}
				items = append(items, entry)
			}
			return json.MarshalIndent(map[string]any{"tokens": items}, "", "  ")
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "pats".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "pats",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

// NewRevocationHook builds the accounts.credential-revocation@1 contributor for ID "pats".
// Security-critical reasons (logout_all, password_change, password_reset, permanent_ban) always
// revoke all active PATs immediately; temp_ban honors hot-reloaded pats.tempBanPolicy.
func NewRevocationHook(st api.Store, runtimeCfg runtimecfg.Reader) access.CredentialRevocationHook {
	return access.CredentialRevocationHook{
		ID: "pats",
		RevokeAccountCredentials: func(ctx context.Context, accountID, reason string, atMillis int64) error {
			if st == nil || accountID == "" {
				return nil
			}
			if reason == access.RevokeReasonTempBan {
				cfg, err := config.Load(ctx, runtimeCfg)
				if err != nil {
					return err
				}
				if cfg.TempBanPolicy != config.TempBanPolicyRevoke {
					return nil
				}
			}
			return st.RevokeAllForAccount(ctx, accountID, atMillis)
		},
	}
}

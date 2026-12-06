// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.vanity without JSON-tagged business structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "vanity".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "vanity",
		Filename: "vanity-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"handle":null,"vouchers":[],"claimedVaultNumbers":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "vanity".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "vanity",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	var handle map[string]any
	if b.Handle != nil {
		handle = map[string]any{
			"handle":           b.Handle.Handle,
			"normalizedHandle": b.Handle.NormalizedHandle,
			"uid":              b.Handle.UID,
			"createdAt":        b.Handle.CreatedAt,
			"updatedAt":        b.Handle.UpdatedAt,
		}
	}
	vouchers := make([]map[string]any, 0, len(b.Vouchers))
	for _, v := range b.Vouchers {
		vouchers = append(vouchers, map[string]any{
			"voucherId":    v.VoucherID,
			"voucherCode":  v.VoucherCode,
			"targetUid":    v.TargetUID,
			"allowedTiers": v.AllowedTiers,
			"status":       v.Status,
			"redeemedUid":  v.RedeemedUID,
			"previousUid":  v.PreviousUID,
			"expiresAt":    v.ExpiresAt,
			"createdAt":    v.CreatedAt,
			"redeemedAt":   v.RedeemedAt,
		})
	}
	claimed := make([]map[string]any, 0, len(b.Claimed))
	for _, c := range b.Claimed {
		claimed = append(claimed, map[string]any{
			"entryId":   c.EntryID,
			"kind":      c.Kind,
			"number":    c.Number,
			"tier":      c.Tier,
			"status":    c.Status,
			"claimedAt": c.ClaimedAt,
		})
	}
	return json.MarshalIndent(map[string]any{
		"handle":              handle,
		"vouchers":            vouchers,
		"claimedVaultNumbers": claimed,
	}, "", "  ")
}

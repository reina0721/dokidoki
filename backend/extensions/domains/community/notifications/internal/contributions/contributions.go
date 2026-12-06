// Package contributions implements cross-leaf passive contribution adapters
// for domains.notifications: dataexport.sources@1 and accounts.cleanup@1.
package contributions

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

// NewExportSource builds the dataexport.sources@1 contribution for domains.notifications.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "notifications",
		Filename: "notifications-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return nil, api.ErrUnavailable
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contribution for domains.notifications.
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "notifications",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return api.ErrUnavailable
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

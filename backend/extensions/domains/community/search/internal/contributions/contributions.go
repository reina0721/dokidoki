// Package contributions implements passive contribution adapters for domains.search:
// dataexport.sources@1 and accounts.cleanup@1.
package contributions

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
)

// NewExportSource builds the dataexport.sources@1 contributor writing search-export.json.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "search",
		Filename: "search-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 anonymization/cleanup hook for domains.search.
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "search",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

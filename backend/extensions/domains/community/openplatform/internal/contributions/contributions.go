// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.openplatform without exposing webhook signing secrets.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "openplatform".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "openplatform",
		Filename: "openplatform-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"webhooks":[],"botCommands":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			hooks := make([]map[string]any, 0, len(bundle.Webhooks))
			for _, h := range bundle.Webhooks {
				hooks = append(hooks, map[string]any{
					"webhookId": h.WebhookID,
					"ownerType": h.OwnerType,
					"ownerId":   h.OwnerID,
					"name":      h.Name,
					"targetUrl": h.TargetURL,
					"events":    h.Events,
					"enabled":   h.Enabled,
					"createdAt": h.CreatedAt,
					"updatedAt": h.UpdatedAt,
				})
			}
			cmds := make([]map[string]any, 0, len(bundle.Invocations))
			for _, c := range bundle.Invocations {
				cmds = append(cmds, map[string]any{
					"invocationId": c.InvocationID,
					"botId":        c.BotID,
					"botHandle":    c.BotHandle,
					"command":      c.Command,
					"contextType":  c.ContextType,
					"contextId":    c.ContextID,
					"status":       c.Status,
					"createdAt":    c.CreatedAt,
				})
			}
			return json.MarshalIndent(map[string]any{
				"webhooks":    hooks,
				"botCommands": cmds,
			}, "", "  ")
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "openplatform".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "openplatform",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

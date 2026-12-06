// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.federation while strictly excluding RSA private key PEM material.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "federation".
// PrivateKeyPEM is NEVER exported.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "federation",
		Filename: "federation-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"actor":null,"followers":[],"activities":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			var actorObj any
			if bundle.Actor != nil {
				actorObj = map[string]any{
					"handle":       bundle.Actor.Handle,
					"displayName":  bundle.Actor.DisplayName,
					"summary":      bundle.Actor.Summary,
					"enabled":      bundle.Actor.Enabled,
					"publicKeyPem": bundle.Actor.PublicKeyPEM,
					"did":          bundle.Actor.DID,
					"createdAt":    bundle.Actor.CreatedAt,
					"updatedAt":    bundle.Actor.UpdatedAt,
				}
			}
			followers := make([]map[string]any, 0, len(bundle.Followers))
			for _, f := range bundle.Followers {
				followers = append(followers, map[string]any{
					"remoteActorId": f.RemoteActorID,
					"remoteDomain":  f.RemoteDomain,
					"status":        f.Status,
					"createdAt":     f.CreatedAt,
				})
			}
			activities := make([]map[string]any, 0, len(bundle.Activities))
			for _, a := range bundle.Activities {
				activities = append(activities, map[string]any{
					"activityId":   a.ActivityID,
					"direction":    a.Direction,
					"activityType": a.ActivityType,
					"objectId":     a.ObjectID,
					"content":      a.Content,
					"createdAt":    a.CreatedAt,
				})
			}
			return json.MarshalIndent(map[string]any{
				"actor":      actorObj,
				"followers":  followers,
				"activities": activities,
			}, "", "  ")
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "federation".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "federation",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

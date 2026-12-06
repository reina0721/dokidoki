// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.playgrounds without JSON-tagged business structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "playgrounds".
func NewExportSource(st api.Store, clk clock.Source) content.ExportSource {
	return content.ExportSource{
		ID:       "playgrounds",
		Filename: "playgrounds-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"achievements":[],"airdropClaims":[],"timeCapsules":[],"raffles":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			now := clock.Now(clk).UTC().UnixMilli()
			return marshalExportBundle(bundle, now)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "playgrounds".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "playgrounds",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle, now int64) ([]byte, error) {
	unlocks := make([]map[string]any, 0, len(b.Unlocks))
	for _, u := range b.Unlocks {
		unlocks = append(unlocks, map[string]any{
			"unlockId":      u.UnlockID,
			"achievementId": u.AchievementID,
			"certNumber":    u.CertNumber,
			"certLabel":     u.CertLabel,
			"certCode":      u.CertCode,
			"unlockedAt":    u.UnlockedAt,
		})
	}
	claims := make([]map[string]any, 0, len(b.Claims))
	for _, c := range b.Claims {
		claims = append(claims, map[string]any{
			"claimId":    c.ClaimID,
			"airdropId":  c.AirdropID,
			"rewardType": c.RewardType,
			"rewardRef":  c.RewardRef,
			"claimedAt":  c.ClaimedAt,
		})
	}
	capsules := make([]map[string]any, 0, len(b.Capsules))
	for _, tc := range b.Capsules {
		unlocked := now >= tc.UnlockAt
		entry := map[string]any{
			"capsuleId":     tc.CapsuleID,
			"title":         tc.Title,
			"visibility":    tc.Visibility,
			"unlockAt":      tc.UnlockAt,
			"unlocked":      unlocked,
			"sealedSummary": tc.SealedSummary,
			"createdAt":     tc.CreatedAt,
		}
		if unlocked {
			entry["content"] = tc.SealedPayload
		}
		capsules = append(capsules, entry)
	}
	raffles := make([]map[string]any, 0, len(b.Raffles))
	for _, r := range b.Raffles {
		raffles = append(raffles, map[string]any{
			"raffleId":    r.RaffleID,
			"targetType":  r.TargetType,
			"targetRef":   r.TargetRef,
			"title":       r.Title,
			"drawMode":    r.DrawMode,
			"winnerCount": r.WinnerCount,
			"drawAt":      r.DrawAt,
			"status":      r.Status,
			"createdAt":   r.CreatedAt,
			"drawnAt":     r.DrawnAt,
		})
	}
	return json.MarshalIndent(map[string]any{
		"achievements":  unlocks,
		"airdropClaims": claims,
		"timeCapsules":  capsules,
		"raffles":       raffles,
	}, "", "  ")
}

// Package contributions builds passive dataexport.sources@1, accounts.cleanup@1,
// and sessionguard.level-guard@1 hooks owned by domains.growth without JSON-tagged business structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
)

// NewLevelGuard builds the sessionguard.level-guard@1 evaluator backed by growth store and runtimecfg.
func NewLevelGuard(st api.Store, rtCfg runtimecfg.Reader) access.LevelGuard {
	return func(ctx context.Context, accountID, action string) (bool, int, int, error) {
		cfg := config.Load(ctx, rtCfg)
		key := api.NormalizeSlug(action)
		req, ok := cfg.ActionLevelRequirements[key]
		if !ok || req <= 0 {
			return true, 0, 0, nil
		}
		if st == nil {
			return false, req, 0, api.ErrStorageUnavailable
		}
		currentLevel, err := st.GetAccountLevel(ctx, accountID)
		if err != nil {
			return false, req, 0, err
		}
		allowed, required := ledger.EvaluateLevelGate(currentLevel, key, cfg.ActionLevelRequirements)
		return allowed, required, currentLevel, nil
	}
}

// NewExportSource builds the dataexport.sources@1 contributor for ID "growth".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "growth",
		Filename: "growth-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"expLedger":[],"quizSessions":[],"checkins":[],"taskProgress":[],"coinJournal":[],"joinedClubs":[],"annualReports":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "growth".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "growth",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	var acct map[string]any
	if b.Account != nil {
		acct = map[string]any{
			"accountId":          b.Account.AccountID,
			"uid":                b.Account.UID,
			"totalExp":           b.Account.TotalExp,
			"level":              b.Account.Level,
			"isFormalMember":     b.Account.IsFormalMember,
			"unlockedPartitions": b.Account.UnlockedPartitions,
			"retroactiveCards":   b.Account.RetroactiveCards,
			"currentStreak":      b.Account.CurrentStreak,
			"longestStreak":      b.Account.LongestStreak,
			"lastCheckinDay":     b.Account.LastCheckinDay,
			"updatedAt":          b.Account.UpdatedAt,
		}
	}

	expRows := make([]map[string]any, 0, len(b.ExpLedger))
	for _, e := range b.ExpLedger {
		expRows = append(expRows, map[string]any{
			"eventId":      e.EventID,
			"action":       e.Action,
			"amount":       e.Amount,
			"dayKey":       e.DayKey,
			"refId":        e.RefID,
			"balanceAfter": e.BalanceAfter,
			"levelAfter":   e.LevelAfter,
			"reason":       e.Reason,
			"createdAt":    e.CreatedAt,
		})
	}

	quizRows := make([]map[string]any, 0, len(b.QuizSessions))
	for _, s := range b.QuizSessions {
		quizRows = append(quizRows, map[string]any{
			"sessionId":    s.SessionID,
			"category":     s.Category,
			"startedAt":    s.StartedAt,
			"expiresAt":    s.ExpiresAt,
			"submittedAt":  s.SubmittedAt,
			"score":        s.Score,
			"correctCount": s.CorrectCount,
			"totalCount":   s.TotalCount,
			"passed":       s.Passed,
			"status":       s.Status,
		})
	}

	checkinRows := make([]map[string]any, 0, len(b.Checkins))
	for _, c := range b.Checkins {
		checkinRows = append(checkinRows, map[string]any{
			"dayKey":       c.DayKey,
			"retroactive":  c.Retroactive,
			"streakAfter":  c.StreakAfter,
			"expAwarded":   c.ExpAwarded,
			"coinsAwarded": c.CoinsAwarded,
			"createdAt":    c.CreatedAt,
		})
	}

	taskRows := make([]map[string]any, 0, len(b.TaskProgress))
	for _, t := range b.TaskProgress {
		taskRows = append(taskRows, map[string]any{
			"taskId":      t.Task.TaskID,
			"periodKey":   t.PeriodKey,
			"progress":    t.Progress,
			"targetCount": t.Task.TargetCount,
			"completed":   t.Completed,
			"completedAt": t.CompletedAt,
			"claimed":     t.Claimed,
			"claimedAt":   t.ClaimedAt,
		})
	}

	var coinBal map[string]any
	if b.CoinBalance != nil {
		coinBal = map[string]any{
			"balance":       b.CoinBalance.Balance,
			"totalCredited": b.CoinBalance.TotalCredited,
			"totalDebited":  b.CoinBalance.TotalDebited,
			"version":       b.CoinBalance.Version,
			"updatedAt":     b.CoinBalance.UpdatedAt,
		}
	}

	journalRows := make([]map[string]any, 0, len(b.CoinJournal))
	for _, j := range b.CoinJournal {
		journalRows = append(journalRows, map[string]any{
			"entryId":       j.EntryID,
			"txId":          j.TxID,
			"debitAccount":  j.DebitAccount,
			"creditAccount": j.CreditAccount,
			"direction":     j.Direction,
			"amount":        j.Amount,
			"reason":        j.Reason,
			"refKind":       j.RefKind,
			"refId":         j.RefID,
			"balanceAfter":  j.BalanceAfter,
			"createdAt":     j.CreatedAt,
		})
	}

	var ownedClub map[string]any
	if b.OwnedFanclub != nil {
		ownedClub = map[string]any{
			"creatorUid":  b.OwnedFanclub.CreatorUID,
			"medalName":   b.OwnedFanclub.MedalName,
			"description": b.OwnedFanclub.Description,
			"memberCount": b.OwnedFanclub.MemberCount,
			"active":      b.OwnedFanclub.Active,
			"createdAt":   b.OwnedFanclub.CreatedAt,
			"updatedAt":   b.OwnedFanclub.UpdatedAt,
		}
	}

	joinedRows := make([]map[string]any, 0, len(b.JoinedClubs))
	for _, m := range b.JoinedClubs {
		joinedRows = append(joinedRows, map[string]any{
			"creatorUid":      m.CreatorUID,
			"medalName":       m.MedalName,
			"intimacy":        m.Intimacy,
			"dailyIntimacy":   m.DailyIntimacy,
			"lastIntimacyDay": m.LastIntimacyDay,
			"level":           m.Level,
			"equipped":        m.Equipped,
			"active":          m.Active,
			"joinedAt":        m.JoinedAt,
		})
	}

	reportRows := make([]map[string]any, 0, len(b.AnnualReports))
	for _, r := range b.AnnualReports {
		reportRows = append(reportRows, map[string]any{
			"year":           r.Year,
			"totalExpEarned": r.TotalExpEarned,
			"levelReached":   r.LevelReached,
			"checkinDays":    r.CheckinDays,
			"longestStreak":  r.LongestStreak,
			"coinsEarned":    r.CoinsEarned,
			"coinsSpent":     r.CoinsSpent,
			"fanclubsJoined": r.FanclubsJoined,
			"quizzesPassed":  r.QuizzesPassed,
			"topTags":        r.TopTags,
			"highlights":     r.Highlights,
			"generatedAt":    r.GeneratedAt,
		})
	}

	payload := map[string]any{
		"account":       acct,
		"expLedger":     expRows,
		"quizSessions":  quizRows,
		"checkins":      checkinRows,
		"taskProgress":  taskRows,
		"coinBalance":   coinBal,
		"coinJournal":   journalRows,
		"ownedFanclub":  ownedClub,
		"joinedClubs":   joinedRows,
		"annualReports": reportRows,
	}
	return json.MarshalIndent(payload, "", "  ")
}

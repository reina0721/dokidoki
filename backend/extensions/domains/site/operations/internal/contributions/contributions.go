// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.operations without JSON-tagged business structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "operations".
// Staff internal notes are strictly excluded from user data exports.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "operations",
		Filename: "operations-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"supportTickets":[],"supportTicketMessages":[],"contestEntries":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "operations".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "operations",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	tickets := make([]map[string]any, 0, len(b.Tickets))
	for _, t := range b.Tickets {
		tickets = append(tickets, map[string]any{
			"id":           t.ID,
			"category":     t.Category,
			"subject":      t.Subject,
			"status":       t.Status,
			"priority":     t.Priority,
			"messageCount": t.MessageCount,
			"lastReplyAt":  t.LastReplyAt,
			"createdAt":    t.CreatedAt,
			"updatedAt":    t.UpdatedAt,
			"closedAt":     t.ClosedAt,
		})
	}

	messages := make([]map[string]any, 0, len(b.TicketMessages))
	for _, m := range b.TicketMessages {
		// Defensive exclusion: never leak staff internal notes in personal data export.
		if m.InternalNote {
			continue
		}
		messages = append(messages, map[string]any{
			"id":         m.ID,
			"ticketId":   m.TicketID,
			"authorRole": m.AuthorRole,
			"body":       m.Body,
			"createdAt":  m.CreatedAt,
		})
	}

	entries := make([]map[string]any, 0, len(b.ContestEntries))
	for _, e := range b.ContestEntries {
		entries = append(entries, map[string]any{
			"id":               e.ID,
			"contestId":        e.ContestID,
			"workType":         e.WorkType,
			"workRef":          e.WorkRef,
			"workTitle":        e.WorkTitle,
			"enrollmentSource": e.EnrollmentSource,
			"popularityScore":  e.PopularityScore,
			"judgeScore":       e.JudgeScore,
			"finalScore":       e.FinalScore,
			"rank":             e.Rank,
			"rewardStatus":     e.RewardStatus,
			"submittedAt":      e.SubmittedAt,
		})
	}

	payload := map[string]any{
		"supportTickets":        tickets,
		"supportTicketMessages": messages,
		"contestEntries":        entries,
	}
	return json.MarshalIndent(payload, "", "  ")
}

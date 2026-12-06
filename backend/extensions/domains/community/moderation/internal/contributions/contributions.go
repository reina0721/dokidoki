// Package contributions builds passive dataexport.sources@1 and accounts.cleanup@1
// hooks owned by domains.moderation without JSON-tagged domain structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// NewExportSource builds the dataexport.sources@1 contributor for ID "moderation".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "moderation",
		Filename: "moderation-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"reports":[],"restrictions":[],"creditScore":null,"creditLedger":[],"penalties":[],"appeals":[],"juryMember":null,"juryVotes":[],"notes":[],"noteRatings":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "moderation".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "moderation",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	reports := make([]map[string]any, 0, len(b.Reports))
	for _, r := range b.Reports {
		reports = append(reports, map[string]any{
			"reportId":       r.ReportID,
			"caseId":         r.CaseID,
			"targetType":     r.TargetType,
			"targetId":       r.TargetID,
			"reasonCategory": r.ReasonCategory,
			"description":    r.Description,
			"evidenceKeys":   r.EvidenceKeys,
			"createdAt":      r.CreatedAt,
		})
	}
	restrictions := make([]map[string]any, 0, len(b.Restrictions))
	for _, r := range b.Restrictions {
		restrictions = append(restrictions, map[string]any{
			"restrictionId":   r.RestrictionID,
			"capability":      r.Capability,
			"reason":          r.Reason,
			"violationClause": r.ViolationClause,
			"issuedAt":        r.IssuedAt,
			"expiresAt":       r.ExpiresAt,
			"revokedAt":       r.RevokedAt,
		})
	}
	ledger := make([]map[string]any, 0, len(b.CreditLedger))
	for _, e := range b.CreditLedger {
		ledger = append(ledger, map[string]any{
			"ledgerId":     e.LedgerID,
			"delta":        e.Delta,
			"balanceAfter": e.BalanceAfter,
			"reason":       e.Reason,
			"refType":      e.RefType,
			"refId":        e.RefID,
			"createdAt":    e.CreatedAt,
		})
	}
	penalties := make([]map[string]any, 0, len(b.Penalties))
	for _, p := range b.Penalties {
		penalties = append(penalties, map[string]any{
			"penaltyId":       p.PenaltyID,
			"caseId":          p.CaseID,
			"targetType":      p.TargetType,
			"targetId":        p.TargetID,
			"violationClause": p.ViolationClause,
			"reason":          p.Reason,
			"capability":      p.Capability,
			"creditDelta":     p.CreditDelta,
			"appealDeadline":  p.AppealDeadline,
			"status":          p.Status,
			"createdAt":       p.CreatedAt,
		})
	}
	appeals := make([]map[string]any, 0, len(b.Appeals))
	for _, a := range b.Appeals {
		appeals = append(appeals, map[string]any{
			"appealId":          a.AppealID,
			"penaltyId":         a.PenaltyID,
			"statement":         a.Statement,
			"evidenceAssetKeys": a.EvidenceAssetKeys,
			"status":            a.Status,
			"resolutionNote":    a.ResolutionNote,
			"createdAt":         a.CreatedAt,
			"reviewedAt":        a.ReviewedAt,
		})
	}
	var juryMember map[string]any
	if b.JuryMember != nil {
		juryMember = map[string]any{
			"status":         b.JuryMember.Status,
			"totalVotes":     b.JuryMember.TotalVotes,
			"consensusVotes": b.JuryMember.ConsensusVotes,
			"joinedAt":       b.JuryMember.JoinedAt,
		}
	}
	juryVotes := make([]map[string]any, 0, len(b.JuryVotes))
	for _, v := range b.JuryVotes {
		juryVotes = append(juryVotes, map[string]any{
			"voteId":     v.VoteID,
			"juryCaseId": v.JuryCaseID,
			"verdict":    v.Verdict,
			"reasonTag":  v.ReasonTag,
			"createdAt":  v.CreatedAt,
		})
	}
	notes := make([]map[string]any, 0, len(b.Notes))
	for _, n := range b.Notes {
		notes = append(notes, map[string]any{
			"noteId":         n.NoteID,
			"targetType":     n.TargetType,
			"targetRef":      n.TargetRef,
			"summary":        n.Summary,
			"classification": n.Classification,
			"sources":        n.Sources,
			"status":         n.Status,
			"createdAt":      n.CreatedAt,
		})
	}
	noteRatings := make([]map[string]any, 0, len(b.NoteRatings))
	for _, r := range b.NoteRatings {
		noteRatings = append(noteRatings, map[string]any{
			"ratingId":    r.RatingID,
			"noteId":      r.NoteID,
			"helpfulness": r.Helpfulness,
			"tags":        r.Tags,
			"createdAt":   r.CreatedAt,
		})
	}
	payload := map[string]any{
		"reports":      reports,
		"restrictions": restrictions,
		"creditScore": map[string]any{
			"score":          b.CreditScore.Score,
			"lastPenaltyAt":  b.CreditScore.LastPenaltyAt,
			"lastRecoveryAt": b.CreditScore.LastRecoveryAt,
			"updatedAt":      b.CreditScore.UpdatedAt,
		},
		"creditLedger": ledger,
		"penalties":    penalties,
		"appeals":      appeals,
		"juryMember":   juryMember,
		"juryVotes":    juryVotes,
		"notes":        notes,
		"noteRatings":  noteRatings,
	}
	return json.MarshalIndent(payload, "", "  ")
}

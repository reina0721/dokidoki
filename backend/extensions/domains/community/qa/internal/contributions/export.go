package contributions

import (
	"encoding/json"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

// marshalExportBundle serializes ExportBundle as camelCase JSON without adding
// wire json tags onto non-HTTP domain structs.
func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	questions := make([]map[string]any, 0, len(bundle.Questions))
	for _, q := range bundle.Questions {
		supps := make([]map[string]any, 0, len(q.Supplements))
		for _, s := range q.Supplements {
			supps = append(supps, map[string]any{
				"supplementId": s.SupplementID,
				"bodyMarkdown": s.BodyMarkdown,
				"createdAt":    s.CreatedAt,
			})
		}
		payouts := make([]map[string]any, 0, len(q.BountyPayouts))
		for _, p := range q.BountyPayouts {
			payouts = append(payouts, map[string]any{
				"answerId":           p.AnswerID,
				"recipientAccountId": p.RecipientAccountID,
				"recipientUid":       p.RecipientUID,
				"amount":             p.Amount,
				"netVotes":           p.NetVotes,
				"settledAt":          p.SettledAt,
			})
		}
		questions = append(questions, map[string]any{
			"questionId":       q.QuestionID,
			"authorAccountId":  q.AuthorAccountID,
			"authorUid":        q.AuthorUID,
			"title":            q.Title,
			"bodyMarkdown":     q.BodyMarkdown,
			"supplements":      supps,
			"topics":           nonNilStrings(q.Topics),
			"tagIds":           nonNilInt64s(q.TagIDs),
			"imageKeys":        nonNilStrings(q.ImageKeys),
			"status":           q.Status,
			"bountyCoins":      q.BountyCoins,
			"bountyEscrowId":   q.BountyEscrowID,
			"bountyStatus":     q.BountyStatus,
			"bountyExpiresAt":  q.BountyExpiresAt,
			"bountyPayouts":    payouts,
			"acceptedAnswerId": q.AcceptedAnswerID,
			"answerCount":      q.AnswerCount,
			"viewCount":        q.ViewCount,
			"createdAt":        q.CreatedAt,
			"updatedAt":        q.UpdatedAt,
		})
	}

	answers := make([]map[string]any, 0, len(bundle.Answers))
	for _, a := range bundle.Answers {
		answers = append(answers, map[string]any{
			"answerId":        a.AnswerID,
			"questionId":      a.QuestionID,
			"authorAccountId": a.AuthorAccountID,
			"authorUid":       a.AuthorUID,
			"bodyMarkdown":    a.BodyMarkdown,
			"imageKeys":       nonNilStrings(a.ImageKeys),
			"currentRevision": a.CurrentRevision,
			"upvotes":         a.Upvotes,
			"downvotes":       a.Downvotes,
			"netVotes":        a.NetVotes,
			"accepted":        a.Accepted,
			"collapsed":       a.Collapsed,
			"collapseReason":  a.CollapseReason,
			"status":          a.Status,
			"createdAt":       a.CreatedAt,
			"updatedAt":       a.UpdatedAt,
		})
	}

	revisions := make([]map[string]any, 0, len(bundle.Revisions))
	for _, r := range bundle.Revisions {
		revisions = append(revisions, map[string]any{
			"answerId":       r.AnswerID,
			"questionId":     r.QuestionID,
			"revisionNumber": r.RevisionNumber,
			"bodyMarkdown":   r.BodyMarkdown,
			"imageKeys":      nonNilStrings(r.ImageKeys),
			"changeSummary":  r.ChangeSummary,
			"createdAt":      r.CreatedAt,
		})
	}

	votes := make([]map[string]any, 0, len(bundle.Votes))
	for _, v := range bundle.Votes {
		votes = append(votes, map[string]any{
			"answerId":   v.AnswerID,
			"questionId": v.QuestionID,
			"value":      v.Value,
			"createdAt":  v.CreatedAt,
			"updatedAt":  v.UpdatedAt,
		})
	}

	mapInvites := func(src []api.QuestionInvitation) []map[string]any {
		out := make([]map[string]any, 0, len(src))
		for _, inv := range src {
			out = append(out, map[string]any{
				"invitationId": inv.InvitationID,
				"questionId":   inv.QuestionID,
				"inviterUid":   inv.InviterUID,
				"inviteeUid":   inv.InviteeUID,
				"message":      inv.Message,
				"createdAt":    inv.CreatedAt,
			})
		}
		return out
	}

	return json.MarshalIndent(map[string]any{
		"questions":           questions,
		"answers":             answers,
		"revisions":           revisions,
		"votes":               votes,
		"sentInvitations":     mapInvites(bundle.SentInvitations),
		"receivedInvitations": mapInvites(bundle.ReceivedInvitations),
	}, "", "  ")
}

func nonNilStrings(in []string) []string {
	out := slices.Clone(in)
	if out == nil {
		return []string{}
	}
	return out
}

func nonNilInt64s(in []int64) []int64 {
	out := slices.Clone(in)
	if out == nil {
		return []int64{}
	}
	return out
}

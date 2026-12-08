package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

type supplementDoc struct {
	SupplementID string `store:"supplementId"`
	BodyMarkdown string `store:"bodyMarkdown"`
	BodyHTML     string `store:"bodyHtml"`
	CreatedAt    int64  `store:"createdAt"`
}

type bountyPayoutDoc struct {
	AnswerID           string `store:"answerId,omitempty"`
	RecipientAccountID string `store:"recipientAccountId"`
	RecipientUID       int64  `store:"recipientUid,omitempty"`
	Amount             int64  `store:"amount"`
	NetVotes           int64  `store:"netVotes,omitempty"`
	SettledAt          int64  `store:"settledAt"`
}

type questionDoc struct {
	BountyDecisionKey     string            `store:"bountyDecisionKey,omitempty"`
	BountyDecisionPayouts []bountyPayoutDoc `store:"bountyDecisionPayouts,omitempty"`
	QuestionID            string            `store:"questionId"`
	AuthorAccountID       string            `store:"authorAccountId"`
	AuthorUID             int64             `store:"authorUid"`
	Title                 string            `store:"title"`
	BodyMarkdown          string            `store:"bodyMarkdown"`
	BodyHTML              string            `store:"bodyHtml"`
	Supplements           []supplementDoc   `store:"supplements"`
	Topics                []string          `store:"topics"`
	TagIDs                []int64           `store:"tagIds"`
	ImageKeys             []string          `store:"imageKeys"`
	Status                string            `store:"status"`
	PriorStatus           string            `store:"priorStatus,omitempty"`
	BountyCoins           int64             `store:"bountyCoins"`
	BountyPayerAccountID  string            `store:"bountyPayerAccountId,omitempty"`
	BountyEscrowID        string            `store:"bountyEscrowId,omitempty"`
	BountyStatus          string            `store:"bountyStatus"`
	BountyExpiresAt       int64             `store:"bountyExpiresAt,omitempty"`
	BountyPayouts         []bountyPayoutDoc `store:"bountyPayouts,omitempty"`
	AcceptedAnswerID      string            `store:"acceptedAnswerId,omitempty"`
	AnswerCount           int64             `store:"answerCount"`
	ViewCount             int64             `store:"viewCount"`
	HotScore              float64           `store:"hotScore"`
	CreatedAt             int64             `store:"createdAt"`
	UpdatedAt             int64             `store:"updatedAt"`
}

type invitationDoc struct {
	InvitationID     string `store:"invitationId"`
	QuestionID       string `store:"questionId"`
	InviterAccountID string `store:"inviterAccountId"`
	InviterUID       int64  `store:"inviterUid"`
	InviteeAccountID string `store:"inviteeAccountId"`
	InviteeUID       int64  `store:"inviteeUid"`
	Message          string `store:"message,omitempty"`
	CreatedAt        int64  `store:"createdAt"`
}

type answerDoc struct {
	AnswerID             string   `store:"answerId"`
	QuestionID           string   `store:"questionId"`
	AuthorAccountID      string   `store:"authorAccountId"`
	AuthorUID            int64    `store:"authorUid"`
	BodyMarkdown         string   `store:"bodyMarkdown"`
	BodyHTML             string   `store:"bodyHtml"`
	ImageKeys            []string `store:"imageKeys"`
	CurrentRevision      int      `store:"currentRevision"`
	Upvotes              int64    `store:"upvotes"`
	Downvotes            int64    `store:"downvotes"`
	NetVotes             int64    `store:"netVotes"`
	WeightedScore        float64  `store:"weightedScore"`
	Accepted             bool     `store:"accepted"`
	Collapsed            bool     `store:"collapsed"`
	CollapseReason       string   `store:"collapseReason,omitempty"`
	CollapsedByModerator bool     `store:"collapsedByModerator"`
	CollapsedByAccountID string   `store:"collapsedByAccountId,omitempty"`
	Status               string   `store:"status"`
	CreatedAt            int64    `store:"createdAt"`
	UpdatedAt            int64    `store:"updatedAt"`
}

type answerRevisionDoc struct {
	AnswerID        string   `store:"answerId"`
	QuestionID      string   `store:"questionId"`
	RevisionNumber  int      `store:"revisionNumber"`
	BodyMarkdown    string   `store:"bodyMarkdown"`
	BodyHTML        string   `store:"bodyHtml"`
	ImageKeys       []string `store:"imageKeys"`
	ChangeSummary   string   `store:"changeSummary,omitempty"`
	EditorAccountID string   `store:"editorAccountId"`
	EditorUID       int64    `store:"editorUid"`
	CreatedAt       int64    `store:"createdAt"`
}

type answerVoteDoc struct {
	AnswerID   string `store:"answerId"`
	QuestionID string `store:"questionId"`
	AccountID  string `store:"accountId"`
	Value      int    `store:"value"`
	CreatedAt  int64  `store:"createdAt"`
	UpdatedAt  int64  `store:"updatedAt"`
}

func toQuestion(d questionDoc) api.Question {
	supps := make([]api.QuestionSupplement, 0, len(d.Supplements))
	for _, s := range d.Supplements {
		supps = append(supps, api.QuestionSupplement{
			SupplementID: s.SupplementID,
			BodyMarkdown: s.BodyMarkdown,
			BodyHTML:     s.BodyHTML,
			CreatedAt:    s.CreatedAt,
		})
	}
	topics := slices.Clone(d.Topics)
	if topics == nil {
		topics = []string{}
	}
	tagIDs := slices.Clone(d.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	imageKeys := slices.Clone(d.ImageKeys)
	if imageKeys == nil {
		imageKeys = []string{}
	}
	bountyStatus := d.BountyStatus
	if bountyStatus == "" {
		bountyStatus = api.BountyStatusNone
	}
	return api.Question{
		QuestionID:       d.QuestionID,
		AuthorAccountID:  d.AuthorAccountID,
		AuthorUID:        d.AuthorUID,
		Title:            d.Title,
		BodyMarkdown:     d.BodyMarkdown,
		BodyHTML:         d.BodyHTML,
		Supplements:      supps,
		Topics:           topics,
		TagIDs:           tagIDs,
		ImageKeys:        imageKeys,
		Status:               d.Status,
		BountyCoins:          d.BountyCoins,
		BountyPayerAccountID: d.BountyPayerAccountID,
		BountyEscrowID:       d.BountyEscrowID,
		BountyStatus:     bountyStatus,
		BountyExpiresAt:  d.BountyExpiresAt,
		BountyPayouts:    fromBountyPayoutDocs(d.BountyPayouts),
		BountyDecision:   api.BountyDecision{Key: d.BountyDecisionKey, Payouts: fromBountyPayoutDocs(d.BountyDecisionPayouts)},
		AcceptedAnswerID: d.AcceptedAnswerID,
		AnswerCount:      d.AnswerCount,
		ViewCount:        d.ViewCount,
		HotScore:         d.HotScore,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

func toBountyPayoutDocs(in []api.BountyPayoutRecord) []bountyPayoutDoc {
	out := make([]bountyPayoutDoc, 0, len(in))
	for _, p := range in {
		out = append(out, bountyPayoutDoc{
			AnswerID:           p.AnswerID,
			RecipientAccountID: p.RecipientAccountID,
			RecipientUID:       p.RecipientUID,
			Amount:             p.Amount,
			NetVotes:           p.NetVotes,
			SettledAt:          p.SettledAt,
		})
	}
	return out
}

func toInvitation(d invitationDoc) api.QuestionInvitation {
	return api.QuestionInvitation{
		InvitationID:     d.InvitationID,
		QuestionID:       d.QuestionID,
		InviterAccountID: d.InviterAccountID,
		InviterUID:       d.InviterUID,
		InviteeAccountID: d.InviteeAccountID,
		InviteeUID:       d.InviteeUID,
		Message:          d.Message,
		CreatedAt:        d.CreatedAt,
	}
}

func toAnswer(d answerDoc) api.Answer {
	imageKeys := slices.Clone(d.ImageKeys)
	if imageKeys == nil {
		imageKeys = []string{}
	}
	return api.Answer{
		AnswerID:             d.AnswerID,
		QuestionID:           d.QuestionID,
		AuthorAccountID:      d.AuthorAccountID,
		AuthorUID:            d.AuthorUID,
		BodyMarkdown:         d.BodyMarkdown,
		BodyHTML:             d.BodyHTML,
		ImageKeys:            imageKeys,
		CurrentRevision:      d.CurrentRevision,
		Upvotes:              d.Upvotes,
		Downvotes:            d.Downvotes,
		NetVotes:             d.NetVotes,
		WeightedScore:        d.WeightedScore,
		Accepted:             d.Accepted,
		Collapsed:            d.Collapsed,
		CollapseReason:       d.CollapseReason,
		CollapsedByModerator: d.CollapsedByModerator,
		CollapsedByAccountID: d.CollapsedByAccountID,
		Status:               d.Status,
		CreatedAt:            d.CreatedAt,
		UpdatedAt:            d.UpdatedAt,
	}
}

func toAnswerRevision(d answerRevisionDoc) api.AnswerRevision {
	imageKeys := slices.Clone(d.ImageKeys)
	if imageKeys == nil {
		imageKeys = []string{}
	}
	return api.AnswerRevision{
		AnswerID:        d.AnswerID,
		QuestionID:      d.QuestionID,
		RevisionNumber:  d.RevisionNumber,
		BodyMarkdown:    d.BodyMarkdown,
		BodyHTML:        d.BodyHTML,
		ImageKeys:       imageKeys,
		ChangeSummary:   d.ChangeSummary,
		EditorAccountID: d.EditorAccountID,
		EditorUID:       d.EditorUID,
		CreatedAt:       d.CreatedAt,
	}
}

func toAnswerVote(d answerVoteDoc) api.AnswerVote {
	return api.AnswerVote{
		AnswerID:   d.AnswerID,
		QuestionID: d.QuestionID,
		AccountID:  d.AccountID,
		Value:      d.Value,
		CreatedAt:  d.CreatedAt,
		UpdatedAt:  d.UpdatedAt,
	}
}

func fromBountyPayoutDocs(docs []bountyPayoutDoc) []api.BountyPayoutRecord {
	payouts := make([]api.BountyPayoutRecord, 0, len(docs))
	for _, p := range docs {
		payouts = append(payouts, api.BountyPayoutRecord{
			AnswerID:           p.AnswerID,
			RecipientAccountID: p.RecipientAccountID,
			RecipientUID:       p.RecipientUID,
			Amount:             p.Amount,
			NetVotes:           p.NetVotes,
			SettledAt:          p.SettledAt,
		})
	}
	return payouts
}

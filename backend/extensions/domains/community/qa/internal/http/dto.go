// Package httpapi implements the HTTP transport handlers and wire DTOs for domains.qa.
package httpapi

import (
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
)

type AuthorCardDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type TagCardDTO struct {
	TagID         int64  `json:"tagId"`
	DefaultLocale string `json:"defaultLocale,omitempty"`
	DisplayName   string `json:"displayName,omitempty"`
}

type ImageUploadSessionRequest struct {
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes"`
}

type ImageUploadGrantDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
	Purpose   string            `json:"purpose"`
}

type CreateQuestionRequest struct {
	Title          string   `json:"title"`
	BodyMarkdown   string   `json:"bodyMarkdown"`
	Topics         []string `json:"topics"`
	TagIDs         []int64  `json:"tagIds"`
	ImageKeys      []string `json:"imageKeys"`
	BountyCoins    int64    `json:"bountyCoins"`
	BountyTTLHours int      `json:"bountyTTLHours"`
}

type UpdateQuestionRequest struct {
	Title        *string  `json:"title"`
	BodyMarkdown *string  `json:"bodyMarkdown"`
	Topics       []string `json:"topics"`
	TopicsSet    bool     `json:"-"`
	TagIDs       []int64  `json:"tagIds"`
	TagIDsSet    bool     `json:"-"`
	ImageKeys    []string `json:"imageKeys"`
	ImageKeysSet bool     `json:"-"`
	Status       *string  `json:"status"`
}

type CreateSupplementRequest struct {
	BodyMarkdown string `json:"bodyMarkdown"`
}

type CreateInvitationRequest struct {
	InviteeUID int64  `json:"inviteeUid"`
	Message    string `json:"message"`
}

type AcceptAnswerRequest struct {
	AnswerID string `json:"answerId"`
}

type CreateAnswerRequest struct {
	BodyMarkdown  string   `json:"bodyMarkdown"`
	ImageKeys     []string `json:"imageKeys"`
	ChangeSummary string   `json:"changeSummary"`
}

type UpdateAnswerRequest struct {
	BodyMarkdown  string   `json:"bodyMarkdown"`
	ImageKeys     []string `json:"imageKeys"`
	ImageKeysSet  bool     `json:"-"`
	ChangeSummary string   `json:"changeSummary"`
}

type VoteAnswerRequest struct {
	Vote string `json:"vote"`
}

type AdminCollapseAnswerRequest struct {
	Reason string `json:"reason"`
}

type QuestionSupplementDTO struct {
	SupplementID string `json:"supplementId"`
	BodyMarkdown string `json:"bodyMarkdown"`
	BodyHTML     string `json:"bodyHtml"`
	CreatedAt    string `json:"createdAt"`
}

type BountyPayoutDTO struct {
	AnswerID     string `json:"answerId,omitempty"`
	RecipientUID int64  `json:"recipientUid,omitempty"`
	Amount       int64  `json:"amount"`
	NetVotes     int64  `json:"netVotes,omitempty"`
	SettledAt    string `json:"settledAt"`
}

type QuestionSummaryDTO struct {
	QuestionID       string         `json:"questionId"`
	AuthorUID        int64          `json:"authorUid"`
	Author           *AuthorCardDTO `json:"author,omitempty"`
	Title            string         `json:"title"`
	Topics           []string       `json:"topics"`
	TagIDs           []int64        `json:"tagIds"`
	Tags             []TagCardDTO   `json:"tags,omitempty"`
	ImageKeys        []string       `json:"imageKeys"`
	Status           string         `json:"status"`
	BountyCoins      int64          `json:"bountyCoins"`
	BountyStatus     string         `json:"bountyStatus"`
	BountyExpiresAt  string         `json:"bountyExpiresAt,omitempty"`
	AcceptedAnswerID string         `json:"acceptedAnswerId,omitempty"`
	AnswerCount      int64          `json:"answerCount"`
	ViewCount        int64          `json:"viewCount"`
	CreatedAt        string         `json:"createdAt"`
	UpdatedAt        string         `json:"updatedAt"`
}

type QuestionDetailDTO struct {
	QuestionSummaryDTO
	BodyMarkdown   string                  `json:"bodyMarkdown"`
	BodyHTML       string                  `json:"bodyHtml"`
	Supplements    []QuestionSupplementDTO `json:"supplements"`
	BountyEscrowID string                  `json:"bountyEscrowId,omitempty"`
	BountyPayouts  []BountyPayoutDTO       `json:"bountyPayouts"`
}

type InvitationDTO struct {
	InvitationID string         `json:"invitationId"`
	QuestionID   string         `json:"questionId"`
	InviterUID   int64          `json:"inviterUid"`
	Inviter      *AuthorCardDTO `json:"inviter,omitempty"`
	InviteeUID   int64          `json:"inviteeUid"`
	Invitee      *AuthorCardDTO `json:"invitee,omitempty"`
	Message      string         `json:"message,omitempty"`
	CreatedAt    string         `json:"createdAt"`
}

type AnswerDTO struct {
	AnswerID        string         `json:"answerId"`
	QuestionID      string         `json:"questionId"`
	AuthorUID       int64          `json:"authorUid"`
	Author          *AuthorCardDTO `json:"author,omitempty"`
	BodyMarkdown    string         `json:"bodyMarkdown"`
	BodyHTML        string         `json:"bodyHtml"`
	ImageKeys       []string       `json:"imageKeys"`
	CurrentRevision int            `json:"currentRevision"`
	Upvotes         int64          `json:"upvotes"`
	Downvotes       int64          `json:"downvotes"`
	NetVotes        int64          `json:"netVotes"`
	WeightedScore   float64        `json:"weightedScore"`
	Accepted        bool           `json:"accepted"`
	Collapsed       bool           `json:"collapsed"`
	CollapseReason  string         `json:"collapseReason,omitempty"`
	Status          string         `json:"status"`
	ViewerVote      string         `json:"viewerVote,omitempty"`
	CreatedAt       string         `json:"createdAt"`
	UpdatedAt       string         `json:"updatedAt"`
}

type AnswerRevisionDTO struct {
	AnswerID       string         `json:"answerId"`
	QuestionID     string         `json:"questionId"`
	RevisionNumber int            `json:"revisionNumber"`
	BodyMarkdown   string         `json:"bodyMarkdown"`
	BodyHTML       string         `json:"bodyHtml"`
	ImageKeys      []string       `json:"imageKeys"`
	ChangeSummary  string         `json:"changeSummary,omitempty"`
	EditorUID      int64          `json:"editorUid"`
	Editor         *AuthorCardDTO `json:"editor,omitempty"`
	CreatedAt      string         `json:"createdAt"`
}

type AnswerVoteResultDTO struct {
	AnswerID       string  `json:"answerId"`
	Upvotes        int64   `json:"upvotes"`
	Downvotes      int64   `json:"downvotes"`
	NetVotes       int64   `json:"netVotes"`
	WeightedScore  float64 `json:"weightedScore"`
	Collapsed      bool    `json:"collapsed"`
	CollapseReason string  `json:"collapseReason,omitempty"`
	ViewerVote     string  `json:"viewerVote,omitempty"`
}

type AcceptAnswerResponseDTO struct {
	Question QuestionDetailDTO `json:"question"`
	Answer   AnswerDTO         `json:"answer"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toAuthorCard(uid int64, accountID string, cards map[string]ports.ProfileCard) *AuthorCardDTO {
	if uid <= 0 && accountID == "" {
		return nil
	}
	out := &AuthorCardDTO{UID: uid}
	if cards != nil {
		if c, ok := cards[accountID]; ok {
			if out.UID == 0 {
				out.UID = c.UID
			}
			out.Username = c.Username
			out.Nickname = c.Nickname
			out.Avatar = c.Avatar
		}
	}
	return out
}

func toTagCards(ids []int64, resolved map[int64]ports.ResolvedTagCard) []TagCardDTO {
	if len(ids) == 0 || len(resolved) == 0 {
		return nil
	}
	out := make([]TagCardDTO, 0, len(ids))
	for _, id := range ids {
		if card, ok := resolved[id]; ok {
			out = append(out, TagCardDTO{
				TagID:         card.TagID,
				DefaultLocale: card.DefaultLocale,
				DisplayName:   card.DisplayName,
			})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func toQuestionSummary(q api.Question, profiles map[string]ports.ProfileCard, tags map[int64]ports.ResolvedTagCard) QuestionSummaryDTO {
	topics := slices.Clone(q.Topics)
	if topics == nil {
		topics = []string{}
	}
	tagIDs := slices.Clone(q.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	images := slices.Clone(q.ImageKeys)
	if images == nil {
		images = []string{}
	}
	return QuestionSummaryDTO{
		QuestionID:       q.QuestionID,
		AuthorUID:        q.AuthorUID,
		Author:           toAuthorCard(q.AuthorUID, q.AuthorAccountID, profiles),
		Title:            q.Title,
		Topics:           topics,
		TagIDs:           tagIDs,
		Tags:             toTagCards(tagIDs, tags),
		ImageKeys:        images,
		Status:           q.Status,
		BountyCoins:      q.BountyCoins,
		BountyStatus:     q.BountyStatus,
		BountyExpiresAt:  formatMillis(q.BountyExpiresAt),
		AcceptedAnswerID: q.AcceptedAnswerID,
		AnswerCount:      q.AnswerCount,
		ViewCount:        q.ViewCount,
		CreatedAt:        formatMillis(q.CreatedAt),
		UpdatedAt:        formatMillis(q.UpdatedAt),
	}
}

func toQuestionDetail(q api.Question, profiles map[string]ports.ProfileCard, tags map[int64]ports.ResolvedTagCard) QuestionDetailDTO {
	supps := make([]QuestionSupplementDTO, 0, len(q.Supplements))
	for _, s := range q.Supplements {
		supps = append(supps, QuestionSupplementDTO{
			SupplementID: s.SupplementID,
			BodyMarkdown: s.BodyMarkdown,
			BodyHTML:     s.BodyHTML,
			CreatedAt:    formatMillis(s.CreatedAt),
		})
	}
	payouts := make([]BountyPayoutDTO, 0, len(q.BountyPayouts))
	for _, p := range q.BountyPayouts {
		payouts = append(payouts, BountyPayoutDTO{
			AnswerID:     p.AnswerID,
			RecipientUID: p.RecipientUID,
			Amount:       p.Amount,
			NetVotes:     p.NetVotes,
			SettledAt:    formatMillis(p.SettledAt),
		})
	}
	return QuestionDetailDTO{
		QuestionSummaryDTO: toQuestionSummary(q, profiles, tags),
		BodyMarkdown:       q.BodyMarkdown,
		BodyHTML:           q.BodyHTML,
		Supplements:        supps,
		BountyEscrowID:     q.BountyEscrowID,
		BountyPayouts:      payouts,
	}
}

func toInvitationDTO(inv api.QuestionInvitation, profiles map[string]ports.ProfileCard) InvitationDTO {
	return InvitationDTO{
		InvitationID: inv.InvitationID,
		QuestionID:   inv.QuestionID,
		InviterUID:   inv.InviterUID,
		Inviter:      toAuthorCard(inv.InviterUID, inv.InviterAccountID, profiles),
		InviteeUID:   inv.InviteeUID,
		Invitee:      toAuthorCard(inv.InviteeUID, inv.InviteeAccountID, profiles),
		Message:      inv.Message,
		CreatedAt:    formatMillis(inv.CreatedAt),
	}
}

func formatVote(v int) string {
	switch v {
	case 1:
		return api.VoteUp
	case -1:
		return api.VoteDown
	default:
		return ""
	}
}

func toAnswerDTO(a api.Answer, profiles map[string]ports.ProfileCard, viewerVote int) AnswerDTO {
	images := slices.Clone(a.ImageKeys)
	if images == nil {
		images = []string{}
	}
	return AnswerDTO{
		AnswerID:        a.AnswerID,
		QuestionID:      a.QuestionID,
		AuthorUID:       a.AuthorUID,
		Author:          toAuthorCard(a.AuthorUID, a.AuthorAccountID, profiles),
		BodyMarkdown:    a.BodyMarkdown,
		BodyHTML:        a.BodyHTML,
		ImageKeys:       images,
		CurrentRevision: a.CurrentRevision,
		Upvotes:         a.Upvotes,
		Downvotes:       a.Downvotes,
		NetVotes:        a.NetVotes,
		WeightedScore:   a.WeightedScore,
		Accepted:        a.Accepted,
		Collapsed:       a.Collapsed,
		CollapseReason:  a.CollapseReason,
		Status:          a.Status,
		ViewerVote:      formatVote(viewerVote),
		CreatedAt:       formatMillis(a.CreatedAt),
		UpdatedAt:       formatMillis(a.UpdatedAt),
	}
}

func toAnswerRevisionDTO(r api.AnswerRevision, profiles map[string]ports.ProfileCard) AnswerRevisionDTO {
	images := slices.Clone(r.ImageKeys)
	if images == nil {
		images = []string{}
	}
	return AnswerRevisionDTO{
		AnswerID:       r.AnswerID,
		QuestionID:     r.QuestionID,
		RevisionNumber: r.RevisionNumber,
		BodyMarkdown:   r.BodyMarkdown,
		BodyHTML:       r.BodyHTML,
		ImageKeys:      images,
		ChangeSummary:  r.ChangeSummary,
		EditorUID:      r.EditorUID,
		Editor:         toAuthorCard(r.EditorUID, r.EditorAccountID, profiles),
		CreatedAt:      formatMillis(r.CreatedAt),
	}
}

func toVoteResultDTO(out api.VoteAnswerOutcome) AnswerVoteResultDTO {
	return AnswerVoteResultDTO{
		AnswerID:       out.Answer.AnswerID,
		Upvotes:        out.Answer.Upvotes,
		Downvotes:      out.Answer.Downvotes,
		NetVotes:       out.Answer.NetVotes,
		WeightedScore:  out.Answer.WeightedScore,
		Collapsed:      out.Answer.Collapsed,
		CollapseReason: out.Answer.CollapseReason,
		ViewerVote:     formatVote(out.ViewerVote),
	}
}

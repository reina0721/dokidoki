package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

type sensitiveWordDoc struct {
	WordID      string `store:"wordId"`
	WordKey     string `store:"wordKey"`
	Word        string `store:"word"`
	Tier        string `store:"tier"`
	Category    string `store:"category"`
	Replacement string `store:"replacement"`
	Enabled     bool   `store:"enabled"`
	CreatedBy   string `store:"createdBy"`
	UpdatedBy   string `store:"updatedBy"`
	CreatedAt   int64  `store:"createdAt"`
	UpdatedAt   int64  `store:"updatedAt"`
}

func toAPISensitiveWord(d sensitiveWordDoc) api.SensitiveWord {
	return api.SensitiveWord{
		WordID:      d.WordID,
		Word:        d.Word,
		Tier:        d.Tier,
		Category:    d.Category,
		Replacement: d.Replacement,
		Enabled:     d.Enabled,
		CreatedBy:   d.CreatedBy,
		UpdatedBy:   d.UpdatedBy,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

type snapshotDoc struct {
	TargetType      string   `store:"targetType"`
	TargetID        string   `store:"targetId"`
	AuthorAccountID string   `store:"authorAccountId"`
	AuthorUID       int64    `store:"authorUid"`
	Title           string   `store:"title"`
	Body            string   `store:"body"`
	MediaKeys       []string `store:"mediaKeys"`
	Status          string   `store:"status"`
	CreatedAt       int64    `store:"createdAt"`
}

func fromSnapshot(s content.ModerationSnapshot) snapshotDoc {
	keys := s.MediaKeys
	if keys == nil {
		keys = []string{}
	}
	return snapshotDoc{
		TargetType:      s.TargetType,
		TargetID:        s.TargetID,
		AuthorAccountID: s.AuthorAccountID,
		AuthorUID:       s.AuthorUID,
		Title:           s.Title,
		Body:            s.Body,
		MediaKeys:       keys,
		Status:          s.Status,
		CreatedAt:       s.CreatedAt,
	}
}

func toSnapshot(d snapshotDoc) content.ModerationSnapshot {
	keys := d.MediaKeys
	if keys == nil {
		keys = []string{}
	}
	return content.ModerationSnapshot{
		TargetType:      d.TargetType,
		TargetID:        d.TargetID,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Title:           d.Title,
		Body:            d.Body,
		MediaKeys:       keys,
		Status:          d.Status,
		CreatedAt:       d.CreatedAt,
	}
}

type moderationCaseDoc struct {
	CaseID           string           `store:"caseId"`
	TargetType       string           `store:"targetType"`
	TargetID         string           `store:"targetId"`
	SubjectAccountID string           `store:"subjectAccountId"`
	SubjectUID       int64            `store:"subjectUid"`
	Status           string           `store:"status"`
	PriorityScore    int              `store:"priorityScore"`
	Escalated        bool             `store:"escalated"`
	EscalatedAt      int64            `store:"escalatedAt"`
	ReportCount      int64            `store:"reportCount"`
	ReasonCounts     map[string]int64 `store:"reasonCounts"`
	Snapshot         snapshotDoc      `store:"snapshot"`
	LeasedBy         string           `store:"leasedBy"`
	LeasedAt         int64            `store:"leasedAt"`
	LeaseExpiresAt   int64            `store:"leaseExpiresAt"`
	Decision         string           `store:"decision"`
	ResolutionNote   string           `store:"resolutionNote"`
	ViolationClause  string           `store:"violationClause"`
	ResolvedBy       string           `store:"resolvedBy"`
	ResolvedAt       int64            `store:"resolvedAt"`
	CreatedAt        int64            `store:"createdAt"`
	UpdatedAt        int64            `store:"updatedAt"`
}

func toAPICase(d moderationCaseDoc) api.ModerationCase {
	rc := d.ReasonCounts
	if rc == nil {
		rc = map[string]int64{}
	}
	return api.ModerationCase{
		CaseID:           d.CaseID,
		TargetType:       d.TargetType,
		TargetID:         d.TargetID,
		SubjectAccountID: d.SubjectAccountID,
		SubjectUID:       d.SubjectUID,
		Status:           d.Status,
		PriorityScore:    d.PriorityScore,
		Escalated:        d.Escalated,
		EscalatedAt:      d.EscalatedAt,
		ReportCount:      d.ReportCount,
		ReasonCounts:     rc,
		Snapshot:         toSnapshot(d.Snapshot),
		LeasedBy:         d.LeasedBy,
		LeasedAt:         d.LeasedAt,
		LeaseExpiresAt:   d.LeaseExpiresAt,
		Decision:         d.Decision,
		ResolutionNote:   d.ResolutionNote,
		ViolationClause:  d.ViolationClause,
		ResolvedBy:       d.ResolvedBy,
		ResolvedAt:       d.ResolvedAt,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

type userReportDoc struct {
	ReportID          string   `store:"reportId"`
	CaseID            string   `store:"caseId"`
	ReporterAccountID string   `store:"reporterAccountId"`
	ReporterUID       int64    `store:"reporterUid"`
	TargetType        string   `store:"targetType"`
	TargetID          string   `store:"targetId"`
	ReasonCategory    string   `store:"reasonCategory"`
	Description       string   `store:"description"`
	EvidenceKeys      []string `store:"evidenceKeys"`
	CreatedAt         int64    `store:"createdAt"`
}

func toAPIReport(d userReportDoc) api.UserReport {
	keys := d.EvidenceKeys
	if keys == nil {
		keys = []string{}
	}
	return api.UserReport{
		ReportID:          d.ReportID,
		CaseID:            d.CaseID,
		ReporterAccountID: d.ReporterAccountID,
		ReporterUID:       d.ReporterUID,
		TargetType:        d.TargetType,
		TargetID:          d.TargetID,
		ReasonCategory:    d.ReasonCategory,
		Description:       d.Description,
		EvidenceKeys:      keys,
		CreatedAt:         d.CreatedAt,
	}
}

type moderationActionDoc struct {
	ActionID         string `store:"actionId"`
	CaseID           string `store:"caseId"`
	TargetType       string `store:"targetType"`
	TargetID         string `store:"targetId"`
	SubjectAccountID string `store:"subjectAccountId"`
	ActorAccountID   string `store:"actorAccountId"`
	Decision         string `store:"decision"`
	Reason           string `store:"reason"`
	ViolationClause  string `store:"violationClause"`
	Capability       string `store:"capability"`
	DurationSeconds  int64  `store:"durationSeconds"`
	CreditDelta      int    `store:"creditDelta"`
	CreatedAt        int64  `store:"createdAt"`
}

func toAPIAction(d moderationActionDoc) api.ModerationAction {
	return api.ModerationAction{
		ActionID:         d.ActionID,
		CaseID:           d.CaseID,
		TargetType:       d.TargetType,
		TargetID:         d.TargetID,
		SubjectAccountID: d.SubjectAccountID,
		ActorAccountID:   d.ActorAccountID,
		Decision:         d.Decision,
		Reason:           d.Reason,
		ViolationClause:  d.ViolationClause,
		Capability:       d.Capability,
		DurationSeconds:  d.DurationSeconds,
		CreditDelta:      d.CreditDelta,
		CreatedAt:        d.CreatedAt,
	}
}

type qaSampleDoc struct {
	SampleID         string `store:"sampleId"`
	CaseID           string `store:"caseId"`
	OriginalReviewer string `store:"originalReviewer"`
	OriginalDecision string `store:"originalDecision"`
	TargetType       string `store:"targetType"`
	TargetID         string `store:"targetId"`
	Status           string `store:"status"`
	Verdict          string `store:"verdict"`
	QAReviewerID     string `store:"qaReviewerId"`
	Note             string `store:"note"`
	DrawnAt          int64  `store:"drawnAt"`
	ReviewedAt       int64  `store:"reviewedAt"`
}

func toAPIQASample(d qaSampleDoc) api.QASample {
	return api.QASample{
		SampleID:         d.SampleID,
		CaseID:           d.CaseID,
		OriginalReviewer: d.OriginalReviewer,
		OriginalDecision: d.OriginalDecision,
		TargetType:       d.TargetType,
		TargetID:         d.TargetID,
		Status:           d.Status,
		Verdict:          d.Verdict,
		QAReviewerID:     d.QAReviewerID,
		Note:             d.Note,
		DrawnAt:          d.DrawnAt,
		ReviewedAt:       d.ReviewedAt,
	}
}

type capabilityRestrictionDoc struct {
	RestrictionID   string `store:"restrictionId"`
	AccountID       string `store:"accountId"`
	UID             int64  `store:"uid"`
	Capability      string `store:"capability"`
	Reason          string `store:"reason"`
	ViolationClause string `store:"violationClause"`
	IssuedBy        string `store:"issuedBy"`
	IssuedAt        int64  `store:"issuedAt"`
	ExpiresAt       *int64 `store:"expiresAt,omitempty"`
	RevokedAt       *int64 `store:"revokedAt,omitempty"`
	RevokedBy       string `store:"revokedBy,omitempty"`
	PenaltyID       string `store:"penaltyId,omitempty"`
}

func toAPICapabilityRestriction(d capabilityRestrictionDoc) api.CapabilityRestriction {
	return api.CapabilityRestriction{
		RestrictionID:   d.RestrictionID,
		AccountID:       d.AccountID,
		UID:             d.UID,
		Capability:      d.Capability,
		Reason:          d.Reason,
		ViolationClause: d.ViolationClause,
		IssuedBy:        d.IssuedBy,
		IssuedAt:        d.IssuedAt,
		ExpiresAt:       d.ExpiresAt,
		RevokedAt:       d.RevokedAt,
		RevokedBy:       d.RevokedBy,
		PenaltyID:       d.PenaltyID,
	}
}

type creditScoreDoc struct {
	AccountID      string `store:"accountId"`
	UID            int64  `store:"uid"`
	Score          int    `store:"score"`
	LastPenaltyAt  int64  `store:"lastPenaltyAt"`
	LastRecoveryAt int64  `store:"lastRecoveryAt"`
	UpdatedAt      int64  `store:"updatedAt"`
}

func toAPICreditScore(d creditScoreDoc) api.CreditScore {
	return api.CreditScore{
		AccountID:      d.AccountID,
		UID:            d.UID,
		Score:          d.Score,
		LastPenaltyAt:  d.LastPenaltyAt,
		LastRecoveryAt: d.LastRecoveryAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

type creditLedgerDoc struct {
	LedgerID       string `store:"ledgerId"`
	AccountID      string `store:"accountId"`
	UID            int64  `store:"uid"`
	Delta          int    `store:"delta"`
	BalanceAfter   int    `store:"balanceAfter"`
	Reason         string `store:"reason"`
	RefType        string `store:"refType"`
	RefID          string `store:"refId"`
	ActorAccountID string `store:"actorAccountId"`
	CreatedAt      int64  `store:"createdAt"`
}

func toAPICreditLedger(d creditLedgerDoc) api.CreditLedgerEntry {
	return api.CreditLedgerEntry{
		LedgerID:       d.LedgerID,
		AccountID:      d.AccountID,
		UID:            d.UID,
		Delta:          d.Delta,
		BalanceAfter:   d.BalanceAfter,
		Reason:         d.Reason,
		RefType:        d.RefType,
		RefID:          d.RefID,
		ActorAccountID: d.ActorAccountID,
		CreatedAt:      d.CreatedAt,
	}
}

type penaltyNoticeDoc struct {
	PenaltyID            string `store:"penaltyId"`
	AccountID            string `store:"accountId"`
	UID                  int64  `store:"uid"`
	CaseID               string `store:"caseId"`
	TargetType           string `store:"targetType"`
	TargetID             string `store:"targetId"`
	ViolationClause      string `store:"violationClause"`
	Reason               string `store:"reason"`
	Capability           string `store:"capability"`
	RestrictionID        string `store:"restrictionId"`
	RestrictionExpiresAt *int64 `store:"restrictionExpiresAt,omitempty"`
	CreditDelta          int    `store:"creditDelta"`
	AppealDeadline       int64  `store:"appealDeadline"`
	Status               string `store:"status"`
	IssuedBy             string `store:"issuedBy"`
	CreatedAt            int64  `store:"createdAt"`
	UpdatedAt            int64  `store:"updatedAt"`
}

func toAPIPenaltyNotice(d penaltyNoticeDoc) api.PenaltyNotice {
	return api.PenaltyNotice{
		PenaltyID:            d.PenaltyID,
		AccountID:            d.AccountID,
		UID:                  d.UID,
		CaseID:               d.CaseID,
		TargetType:           d.TargetType,
		TargetID:             d.TargetID,
		ViolationClause:      d.ViolationClause,
		Reason:               d.Reason,
		Capability:           d.Capability,
		RestrictionID:        d.RestrictionID,
		RestrictionExpiresAt: d.RestrictionExpiresAt,
		CreditDelta:          d.CreditDelta,
		AppealDeadline:       d.AppealDeadline,
		Status:               d.Status,
		IssuedBy:             d.IssuedBy,
		CreatedAt:            d.CreatedAt,
		UpdatedAt:            d.UpdatedAt,
	}
}

type moderationAppealDoc struct {
	AppealID          string   `store:"appealId"`
	PenaltyID         string   `store:"penaltyId"`
	AccountID         string   `store:"accountId"`
	UID               int64    `store:"uid"`
	Statement         string   `store:"statement"`
	EvidenceAssetKeys []string `store:"evidenceAssetKeys"`
	Status            string   `store:"status"`
	ReviewerID        string   `store:"reviewerId"`
	ResolutionNote    string   `store:"resolutionNote"`
	CreatedAt         int64    `store:"createdAt"`
	ReviewedAt        int64    `store:"reviewedAt"`
}

func toAPIAppeal(d moderationAppealDoc) api.ModerationAppeal {
	keys := d.EvidenceAssetKeys
	if keys == nil {
		keys = []string{}
	}
	return api.ModerationAppeal{
		AppealID:          d.AppealID,
		PenaltyID:         d.PenaltyID,
		AccountID:         d.AccountID,
		UID:               d.UID,
		Statement:         d.Statement,
		EvidenceAssetKeys: keys,
		Status:            d.Status,
		ReviewerID:        d.ReviewerID,
		ResolutionNote:    d.ResolutionNote,
		CreatedAt:         d.CreatedAt,
		ReviewedAt:        d.ReviewedAt,
	}
}

type juryMemberDoc struct {
	AccountID      string `store:"accountId"`
	UID            int64  `store:"uid"`
	Status         string `store:"status"`
	TotalVotes     int64  `store:"totalVotes"`
	ConsensusVotes int64  `store:"consensusVotes"`
	JoinedAt       int64  `store:"joinedAt"`
	UpdatedAt      int64  `store:"updatedAt"`
}

func toAPIJuryMember(d juryMemberDoc) api.JuryMember {
	return api.JuryMember{
		AccountID:      d.AccountID,
		UID:            d.UID,
		Status:         d.Status,
		TotalVotes:     d.TotalVotes,
		ConsensusVotes: d.ConsensusVotes,
		JoinedAt:       d.JoinedAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

type juryCaseDoc struct {
	JuryCaseID         string   `store:"juryCaseId"`
	SourceCaseID       string   `store:"sourceCaseId"`
	TargetType         string   `store:"targetType"`
	TargetID           string   `store:"targetId"`
	SubjectAccountID   string   `store:"subjectAccountId"`
	ReporterAccountIDs []string `store:"reporterAccountIds"`
	ReasonCategory     string   `store:"reasonCategory"`
	ScrubbedTitle      string   `store:"scrubbedTitle"`
	ScrubbedBody       string   `store:"scrubbedBody"`
	ScrubbedContext    string   `store:"scrubbedContext"`
	Status             string   `store:"status"`
	FinalVerdict       string   `store:"finalVerdict"`
	ViolationVotes     int      `store:"violationVotes"`
	NoViolationVotes   int      `store:"noViolationVotes"`
	AbstainVotes       int      `store:"abstainVotes"`
	TotalVotes         int      `store:"totalVotes"`
	CreatedBy          string   `store:"createdBy"`
	CreatedAt          int64    `store:"createdAt"`
	SettledAt          int64    `store:"settledAt"`
}

func toAPIJuryCase(d juryCaseDoc) api.JuryCase {
	reps := d.ReporterAccountIDs
	if reps == nil {
		reps = []string{}
	}
	return api.JuryCase{
		JuryCaseID:         d.JuryCaseID,
		SourceCaseID:       d.SourceCaseID,
		TargetType:         d.TargetType,
		TargetID:           d.TargetID,
		SubjectAccountID:   d.SubjectAccountID,
		ReporterAccountIDs: reps,
		ReasonCategory:     d.ReasonCategory,
		ScrubbedTitle:      d.ScrubbedTitle,
		ScrubbedBody:       d.ScrubbedBody,
		ScrubbedContext:    d.ScrubbedContext,
		Status:             d.Status,
		FinalVerdict:       d.FinalVerdict,
		ViolationVotes:     d.ViolationVotes,
		NoViolationVotes:   d.NoViolationVotes,
		AbstainVotes:       d.AbstainVotes,
		TotalVotes:         d.TotalVotes,
		CreatedBy:          d.CreatedBy,
		CreatedAt:          d.CreatedAt,
		SettledAt:          d.SettledAt,
	}
}

type juryVoteDoc struct {
	VoteID         string `store:"voteId"`
	JuryCaseID     string `store:"juryCaseId"`
	JurorAccountID string `store:"jurorAccountId"`
	Verdict        string `store:"verdict"`
	ReasonTag      string `store:"reasonTag"`
	CreatedAt      int64  `store:"createdAt"`
}

func toAPIJuryVote(d juryVoteDoc) api.JuryVote {
	return api.JuryVote{
		VoteID:         d.VoteID,
		JuryCaseID:     d.JuryCaseID,
		JurorAccountID: d.JurorAccountID,
		Verdict:        d.Verdict,
		ReasonTag:      d.ReasonTag,
		CreatedAt:      d.CreatedAt,
	}
}

type communityNoteDoc struct {
	NoteID             string   `store:"noteId"`
	TargetType         string   `store:"targetType"`
	TargetRef          string   `store:"targetRef"`
	AuthorAccountID    string   `store:"authorAccountId"`
	AuthorUID          int64    `store:"authorUid"`
	Summary            string   `store:"summary"`
	Classification     string   `store:"classification"`
	Sources            []string `store:"sources"`
	Status             string   `store:"status"`
	TotalRaters        int      `store:"totalRaters"`
	HelpfulCount       int      `store:"helpfulCount"`
	SomewhatCount      int      `store:"somewhatCount"`
	NotHelpfulCount    int      `store:"notHelpfulCount"`
	TotalHelpfulRatio  float64  `store:"totalHelpfulRatio"`
	GroupACount        int      `store:"groupACount"`
	GroupAHelpfulRatio float64  `store:"groupAHelpfulRatio"`
	GroupBCount        int      `store:"groupBCount"`
	GroupBHelpfulRatio float64  `store:"groupBHelpfulRatio"`
	PublishedAt        int64    `store:"publishedAt"`
	CreatedAt          int64    `store:"createdAt"`
	UpdatedAt          int64    `store:"updatedAt"`
}

func toAPICommunityNote(d communityNoteDoc) api.CommunityNote {
	src := d.Sources
	if src == nil {
		src = []string{}
	}
	return api.CommunityNote{
		NoteID:             d.NoteID,
		TargetType:         d.TargetType,
		TargetRef:          d.TargetRef,
		AuthorAccountID:    d.AuthorAccountID,
		AuthorUID:          d.AuthorUID,
		Summary:            d.Summary,
		Classification:     d.Classification,
		Sources:            src,
		Status:             d.Status,
		TotalRaters:        d.TotalRaters,
		HelpfulCount:       d.HelpfulCount,
		SomewhatCount:      d.SomewhatCount,
		NotHelpfulCount:    d.NotHelpfulCount,
		TotalHelpfulRatio:  d.TotalHelpfulRatio,
		GroupACount:        d.GroupACount,
		GroupAHelpfulRatio: d.GroupAHelpfulRatio,
		GroupBCount:        d.GroupBCount,
		GroupBHelpfulRatio: d.GroupBHelpfulRatio,
		PublishedAt:        d.PublishedAt,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

type communityNoteRatingDoc struct {
	RatingID       string   `store:"ratingId"`
	NoteID         string   `store:"noteId"`
	RaterAccountID string   `store:"raterAccountId"`
	Helpfulness    string   `store:"helpfulness"`
	Tags           []string `store:"tags"`
	FactorScore    *float64 `store:"factorScore,omitempty"`
	CreatedAt      int64    `store:"createdAt"`
}

func toAPICommunityNoteRating(d communityNoteRatingDoc) api.CommunityNoteRating {
	tags := d.Tags
	if tags == nil {
		tags = []string{}
	}
	return api.CommunityNoteRating{
		RatingID:       d.RatingID,
		NoteID:         d.NoteID,
		RaterAccountID: d.RaterAccountID,
		Helpfulness:    d.Helpfulness,
		Tags:           tags,
		FactorScore:    d.FactorScore,
		CreatedAt:      d.CreatedAt,
	}
}

package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

type sensitiveWordDoc struct {
	WordID      string `bson:"wordId"`
	WordKey     string `bson:"wordKey"`
	Word        string `bson:"word"`
	Tier        string `bson:"tier"`
	Category    string `bson:"category"`
	Replacement string `bson:"replacement"`
	Enabled     bool   `bson:"enabled"`
	CreatedBy   string `bson:"createdBy"`
	UpdatedBy   string `bson:"updatedBy"`
	CreatedAt   int64  `bson:"createdAt"`
	UpdatedAt   int64  `bson:"updatedAt"`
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
	TargetType      string   `bson:"targetType"`
	TargetID        string   `bson:"targetId"`
	AuthorAccountID string   `bson:"authorAccountId"`
	AuthorUID       int64    `bson:"authorUid"`
	Title           string   `bson:"title"`
	Body            string   `bson:"body"`
	MediaKeys       []string `bson:"mediaKeys"`
	Status          string   `bson:"status"`
	CreatedAt       int64    `bson:"createdAt"`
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
	CaseID           string           `bson:"caseId"`
	TargetType       string           `bson:"targetType"`
	TargetID         string           `bson:"targetId"`
	SubjectAccountID string           `bson:"subjectAccountId"`
	SubjectUID       int64            `bson:"subjectUid"`
	Status           string           `bson:"status"`
	PriorityScore    int              `bson:"priorityScore"`
	Escalated        bool             `bson:"escalated"`
	EscalatedAt      int64            `bson:"escalatedAt"`
	ReportCount      int64            `bson:"reportCount"`
	ReasonCounts     map[string]int64 `bson:"reasonCounts"`
	Snapshot         snapshotDoc      `bson:"snapshot"`
	LeasedBy         string           `bson:"leasedBy"`
	LeasedAt         int64            `bson:"leasedAt"`
	LeaseExpiresAt   int64            `bson:"leaseExpiresAt"`
	Decision         string           `bson:"decision"`
	ResolutionNote   string           `bson:"resolutionNote"`
	ViolationClause  string           `bson:"violationClause"`
	ResolvedBy       string           `bson:"resolvedBy"`
	ResolvedAt       int64            `bson:"resolvedAt"`
	CreatedAt        int64            `bson:"createdAt"`
	UpdatedAt        int64            `bson:"updatedAt"`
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
	ReportID          string   `bson:"reportId"`
	CaseID            string   `bson:"caseId"`
	ReporterAccountID string   `bson:"reporterAccountId"`
	ReporterUID       int64    `bson:"reporterUid"`
	TargetType        string   `bson:"targetType"`
	TargetID          string   `bson:"targetId"`
	ReasonCategory    string   `bson:"reasonCategory"`
	Description       string   `bson:"description"`
	EvidenceKeys      []string `bson:"evidenceKeys"`
	CreatedAt         int64    `bson:"createdAt"`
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
	ActionID         string `bson:"actionId"`
	CaseID           string `bson:"caseId"`
	TargetType       string `bson:"targetType"`
	TargetID         string `bson:"targetId"`
	SubjectAccountID string `bson:"subjectAccountId"`
	ActorAccountID   string `bson:"actorAccountId"`
	Decision         string `bson:"decision"`
	Reason           string `bson:"reason"`
	ViolationClause  string `bson:"violationClause"`
	Capability       string `bson:"capability"`
	DurationSeconds  int64  `bson:"durationSeconds"`
	CreditDelta      int    `bson:"creditDelta"`
	CreatedAt        int64  `bson:"createdAt"`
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
	SampleID         string `bson:"sampleId"`
	CaseID           string `bson:"caseId"`
	OriginalReviewer string `bson:"originalReviewer"`
	OriginalDecision string `bson:"originalDecision"`
	TargetType       string `bson:"targetType"`
	TargetID         string `bson:"targetId"`
	Status           string `bson:"status"`
	Verdict          string `bson:"verdict"`
	QAReviewerID     string `bson:"qaReviewerId"`
	Note             string `bson:"note"`
	DrawnAt          int64  `bson:"drawnAt"`
	ReviewedAt       int64  `bson:"reviewedAt"`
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
	RestrictionID   string `bson:"restrictionId"`
	AccountID       string `bson:"accountId"`
	UID             int64  `bson:"uid"`
	Capability      string `bson:"capability"`
	Reason          string `bson:"reason"`
	ViolationClause string `bson:"violationClause"`
	IssuedBy        string `bson:"issuedBy"`
	IssuedAt        int64  `bson:"issuedAt"`
	ExpiresAt       *int64 `bson:"expiresAt,omitempty"`
	RevokedAt       *int64 `bson:"revokedAt,omitempty"`
	RevokedBy       string `bson:"revokedBy,omitempty"`
	PenaltyID       string `bson:"penaltyId,omitempty"`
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
	AccountID      string `bson:"accountId"`
	UID            int64  `bson:"uid"`
	Score          int    `bson:"score"`
	LastPenaltyAt  int64  `bson:"lastPenaltyAt"`
	LastRecoveryAt int64  `bson:"lastRecoveryAt"`
	UpdatedAt      int64  `bson:"updatedAt"`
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
	LedgerID       string `bson:"ledgerId"`
	AccountID      string `bson:"accountId"`
	UID            int64  `bson:"uid"`
	Delta          int    `bson:"delta"`
	BalanceAfter   int    `bson:"balanceAfter"`
	Reason         string `bson:"reason"`
	RefType        string `bson:"refType"`
	RefID          string `bson:"refId"`
	ActorAccountID string `bson:"actorAccountId"`
	CreatedAt      int64  `bson:"createdAt"`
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
	PenaltyID            string `bson:"penaltyId"`
	AccountID            string `bson:"accountId"`
	UID                  int64  `bson:"uid"`
	CaseID               string `bson:"caseId"`
	TargetType           string `bson:"targetType"`
	TargetID             string `bson:"targetId"`
	ViolationClause      string `bson:"violationClause"`
	Reason               string `bson:"reason"`
	Capability           string `bson:"capability"`
	RestrictionID        string `bson:"restrictionId"`
	RestrictionExpiresAt *int64 `bson:"restrictionExpiresAt,omitempty"`
	CreditDelta          int    `bson:"creditDelta"`
	AppealDeadline       int64  `bson:"appealDeadline"`
	Status               string `bson:"status"`
	IssuedBy             string `bson:"issuedBy"`
	CreatedAt            int64  `bson:"createdAt"`
	UpdatedAt            int64  `bson:"updatedAt"`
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
	AppealID          string   `bson:"appealId"`
	PenaltyID         string   `bson:"penaltyId"`
	AccountID         string   `bson:"accountId"`
	UID               int64    `bson:"uid"`
	Statement         string   `bson:"statement"`
	EvidenceAssetKeys []string `bson:"evidenceAssetKeys"`
	Status            string   `bson:"status"`
	ReviewerID        string   `bson:"reviewerId"`
	ResolutionNote    string   `bson:"resolutionNote"`
	CreatedAt         int64    `bson:"createdAt"`
	ReviewedAt        int64    `bson:"reviewedAt"`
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
	AccountID      string `bson:"accountId"`
	UID            int64  `bson:"uid"`
	Status         string `bson:"status"`
	TotalVotes     int64  `bson:"totalVotes"`
	ConsensusVotes int64  `bson:"consensusVotes"`
	JoinedAt       int64  `bson:"joinedAt"`
	UpdatedAt      int64  `bson:"updatedAt"`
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
	JuryCaseID         string   `bson:"juryCaseId"`
	SourceCaseID       string   `bson:"sourceCaseId"`
	TargetType         string   `bson:"targetType"`
	TargetID           string   `bson:"targetId"`
	SubjectAccountID   string   `bson:"subjectAccountId"`
	ReporterAccountIDs []string `bson:"reporterAccountIds"`
	ReasonCategory     string   `bson:"reasonCategory"`
	ScrubbedTitle      string   `bson:"scrubbedTitle"`
	ScrubbedBody       string   `bson:"scrubbedBody"`
	ScrubbedContext    string   `bson:"scrubbedContext"`
	Status             string   `bson:"status"`
	FinalVerdict       string   `bson:"finalVerdict"`
	ViolationVotes     int      `bson:"violationVotes"`
	NoViolationVotes   int      `bson:"noViolationVotes"`
	AbstainVotes       int      `bson:"abstainVotes"`
	TotalVotes         int      `bson:"totalVotes"`
	CreatedBy          string   `bson:"createdBy"`
	CreatedAt          int64    `bson:"createdAt"`
	SettledAt          int64    `bson:"settledAt"`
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
	VoteID         string `bson:"voteId"`
	JuryCaseID     string `bson:"juryCaseId"`
	JurorAccountID string `bson:"jurorAccountId"`
	Verdict        string `bson:"verdict"`
	ReasonTag      string `bson:"reasonTag"`
	CreatedAt      int64  `bson:"createdAt"`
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
	NoteID             string   `bson:"noteId"`
	TargetType         string   `bson:"targetType"`
	TargetRef          string   `bson:"targetRef"`
	AuthorAccountID    string   `bson:"authorAccountId"`
	AuthorUID          int64    `bson:"authorUid"`
	Summary            string   `bson:"summary"`
	Classification     string   `bson:"classification"`
	Sources            []string `bson:"sources"`
	Status             string   `bson:"status"`
	TotalRaters        int      `bson:"totalRaters"`
	HelpfulCount       int      `bson:"helpfulCount"`
	SomewhatCount      int      `bson:"somewhatCount"`
	NotHelpfulCount    int      `bson:"notHelpfulCount"`
	TotalHelpfulRatio  float64  `bson:"totalHelpfulRatio"`
	GroupACount        int      `bson:"groupACount"`
	GroupAHelpfulRatio float64  `bson:"groupAHelpfulRatio"`
	GroupBCount        int      `bson:"groupBCount"`
	GroupBHelpfulRatio float64  `bson:"groupBHelpfulRatio"`
	PublishedAt        int64    `bson:"publishedAt"`
	CreatedAt          int64    `bson:"createdAt"`
	UpdatedAt          int64    `bson:"updatedAt"`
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
	RatingID       string   `bson:"ratingId"`
	NoteID         string   `bson:"noteId"`
	RaterAccountID string   `bson:"raterAccountId"`
	Helpfulness    string   `bson:"helpfulness"`
	Tags           []string `bson:"tags"`
	FactorScore    *float64 `bson:"factorScore,omitempty"`
	CreatedAt      int64    `bson:"createdAt"`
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

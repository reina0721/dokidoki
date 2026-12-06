package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// memStore is a full in-memory implementation of api.Store and api.DemotionChecker for unit tests.
type memStore struct {
	mu           sync.Mutex
	seq          int64
	words        map[string]api.SensitiveWord
	cases        map[string]api.ModerationCase
	reports      map[string]api.UserReport
	actions      []api.ModerationAction
	qaSamples    map[string]api.QASample
	restrictions map[string]api.CapabilityRestriction // key: accountID:capability
	creditScores map[string]api.CreditScore
	creditLedger []api.CreditLedgerEntry
	penalties    map[string]api.PenaltyNotice
	appeals      map[string]api.ModerationAppeal
	juryMembers  map[string]api.JuryMember
	juryCases    map[string]api.JuryCase
	juryVotes    []api.JuryVote
	notes        map[string]api.CommunityNote
	noteRatings  []api.CommunityNoteRating
}

func newMemStore() *memStore {
	return &memStore{
		words:        map[string]api.SensitiveWord{},
		cases:        map[string]api.ModerationCase{},
		reports:      map[string]api.UserReport{},
		qaSamples:    map[string]api.QASample{},
		restrictions: map[string]api.CapabilityRestriction{},
		creditScores: map[string]api.CreditScore{},
		penalties:    map[string]api.PenaltyNotice{},
		appeals:      map[string]api.ModerationAppeal{},
		juryMembers:  map[string]api.JuryMember{},
		juryCases:    map[string]api.JuryCase{},
		notes:        map[string]api.CommunityNote{},
	}
}

func (m *memStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%04d", prefix, m.seq)
}

func (m *memStore) IsDemoted(ctx context.Context, accountID string) (bool, error) {
	r, found, err := m.GetActiveCapabilityRestriction(ctx, accountID, api.CapRecommendDemote, 0)
	if err != nil {
		return false, err
	}
	return found && r.IsActiveAt(0), nil
}

// --- Sensitive Words ---

func (m *memStore) ListSensitiveWords(_ context.Context, q api.SensitiveWordQuery) ([]api.SensitiveWord, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.SensitiveWord
	for _, w := range m.words {
		if q.Tier != "" && w.Tier != q.Tier {
			continue
		}
		if q.Category != "" && w.Category != q.Category {
			continue
		}
		if q.Enabled != nil && w.Enabled != *q.Enabled {
			continue
		}
		if q.Keyword != "" && !strings.Contains(strings.ToLower(w.Word), strings.ToLower(q.Keyword)) {
			continue
		}
		list = append(list, w)
	}
	slices.SortFunc(list, func(a, b api.SensitiveWord) int {
		if a.UpdatedAt != b.UpdatedAt {
			return int(b.UpdatedAt - a.UpdatedAt)
		}
		return strings.Compare(b.WordID, a.WordID)
	})
	return paginateSlice(list, q.Page, q.PageSize), int64(len(list)), nil
}

func (m *memStore) ListAllEnabledSensitiveWords(_ context.Context) ([]api.SensitiveWord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.SensitiveWord
	for _, w := range m.words {
		if w.Enabled {
			list = append(list, w)
		}
	}
	return list, nil
}

func (m *memStore) CreateSensitiveWord(_ context.Context, in api.SensitiveWordInput) (api.SensitiveWord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(in.Word))
	for _, existing := range m.words {
		if strings.ToLower(existing.Word) == key {
			return api.SensitiveWord{}, api.ErrDuplicateWord
		}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	w := api.SensitiveWord{
		WordID:      m.nextID("word"),
		Word:        strings.TrimSpace(in.Word),
		Tier:        in.Tier,
		Category:    in.Category,
		Replacement: in.Replacement,
		Enabled:     enabled,
		CreatedBy:   in.ActorID,
		UpdatedBy:   in.ActorID,
		CreatedAt:   in.Now,
		UpdatedAt:   in.Now,
	}
	m.words[w.WordID] = w
	return w, nil
}

func (m *memStore) BulkUpsertSensitiveWords(_ context.Context, items []api.SensitiveWordInput) (int, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	created, updated := 0, 0
	for _, it := range items {
		key := strings.ToLower(strings.TrimSpace(it.Word))
		enabled := true
		if it.Enabled != nil {
			enabled = *it.Enabled
		}
		foundID := ""
		for id, ex := range m.words {
			if strings.ToLower(ex.Word) == key {
				foundID = id
				break
			}
		}
		if foundID != "" {
			ex := m.words[foundID]
			ex.Word = strings.TrimSpace(it.Word)
			ex.Tier = it.Tier
			ex.Category = it.Category
			ex.Replacement = it.Replacement
			ex.Enabled = enabled
			ex.UpdatedBy = it.ActorID
			ex.UpdatedAt = it.Now
			m.words[foundID] = ex
			updated++
		} else {
			w := api.SensitiveWord{
				WordID:      m.nextID("word"),
				Word:        strings.TrimSpace(it.Word),
				Tier:        it.Tier,
				Category:    it.Category,
				Replacement: it.Replacement,
				Enabled:     enabled,
				CreatedBy:   it.ActorID,
				UpdatedBy:   it.ActorID,
				CreatedAt:   it.Now,
				UpdatedAt:   it.Now,
			}
			m.words[w.WordID] = w
			created++
		}
	}
	return created, updated, nil
}

func (m *memStore) UpdateSensitiveWord(_ context.Context, wordID string, patch api.SensitiveWordPatch) (api.SensitiveWord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.words[wordID]
	if !ok {
		return api.SensitiveWord{}, api.ErrNotFound
	}
	if patch.Word != nil {
		key := strings.ToLower(strings.TrimSpace(*patch.Word))
		for id, ex := range m.words {
			if id != wordID && strings.ToLower(ex.Word) == key {
				return api.SensitiveWord{}, api.ErrDuplicateWord
			}
		}
		w.Word = *patch.Word
	}
	if patch.Tier != nil {
		w.Tier = *patch.Tier
	}
	if patch.Category != nil {
		w.Category = *patch.Category
	}
	if patch.Replacement != nil {
		w.Replacement = *patch.Replacement
	}
	if patch.Enabled != nil {
		w.Enabled = *patch.Enabled
	}
	w.UpdatedBy = patch.ActorID
	w.UpdatedAt = patch.Now
	m.words[wordID] = w
	return w, nil
}

func (m *memStore) DeleteSensitiveWord(_ context.Context, wordID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.words[wordID]; !ok {
		return api.ErrNotFound
	}
	delete(m.words, wordID)
	return nil
}

// --- Cases, Reports, Actions & QA ---

func (m *memStore) SubmitReportAndMergeCase(_ context.Context, report api.UserReport, snapshot content.ModerationSnapshot, basePriority int, escalationThreshold int, now int64) (api.SubmitReportOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var targetCase *api.ModerationCase
	for id, c := range m.cases {
		if c.TargetType == report.TargetType && c.TargetID == report.TargetID && (c.Status == api.CaseStatusOpen || c.Status == api.CaseStatusInReview) {
			cp := m.cases[id]
			targetCase = &cp
			break
		}
	}

	if targetCase == nil {
		cid := m.nextID("case")
		escalated := escalationThreshold > 0 && 1 >= escalationThreshold
		prio := basePriority
		var escAt int64
		if escalated {
			prio += escalationPriorityBump
			escAt = now
		}
		c := api.ModerationCase{
			CaseID:           cid,
			TargetType:       report.TargetType,
			TargetID:         report.TargetID,
			SubjectAccountID: snapshot.AuthorAccountID,
			SubjectUID:       snapshot.AuthorUID,
			Status:           api.CaseStatusOpen,
			PriorityScore:    prio,
			Escalated:        escalated,
			EscalatedAt:      escAt,
			ReportCount:      1,
			ReasonCounts:     map[string]int64{report.ReasonCategory: 1},
			Snapshot:         snapshot,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		m.cases[cid] = c
		report.ReportID = m.nextID("rep")
		report.CaseID = cid
		report.CreatedAt = now
		m.reports[report.ReportID] = report
		return api.SubmitReportOutcome{Report: report, Case: c, Escalated: escalated}, nil
	}

	for _, existing := range m.reports {
		if existing.CaseID == targetCase.CaseID && existing.ReporterAccountID == report.ReporterAccountID {
			return api.SubmitReportOutcome{}, api.ErrDuplicateReport
		}
	}
	report.ReportID = m.nextID("rep")
	report.CaseID = targetCase.CaseID
	report.CreatedAt = now
	m.reports[report.ReportID] = report

	rc := maps.Clone(targetCase.ReasonCounts)
	if rc == nil {
		rc = map[string]int64{}
	}
	rc[report.ReasonCategory]++
	targetCase.ReasonCounts = rc
	targetCase.ReportCount++
	targetCase.PriorityScore += 5
	if basePriority > targetCase.PriorityScore {
		targetCase.PriorityScore = basePriority
	}
	if !targetCase.Escalated && escalationThreshold > 0 && targetCase.ReportCount >= int64(escalationThreshold) {
		targetCase.Escalated = true
		targetCase.EscalatedAt = now
		targetCase.PriorityScore += escalationPriorityBump
	}
	targetCase.UpdatedAt = now
	m.cases[targetCase.CaseID] = *targetCase
	return api.SubmitReportOutcome{Report: report, Case: *targetCase, Escalated: targetCase.Escalated}, nil
}

func (m *memStore) ListMyReports(_ context.Context, reporterAccountID, status string, page, pageSize int) ([]api.UserReportWithReceipt, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.UserReportWithReceipt
	for _, r := range m.reports {
		if r.ReporterAccountID != reporterAccountID {
			continue
		}
		c := m.cases[r.CaseID]
		if status != "" && c.Status != status {
			continue
		}
		list = append(list, api.UserReportWithReceipt{
			Report:         r,
			CaseStatus:     c.Status,
			CaseDecision:   c.Decision,
			ResolutionNote: c.ResolutionNote,
			ResolvedAt:     c.ResolvedAt,
		})
	}
	slices.SortFunc(list, func(a, b api.UserReportWithReceipt) int {
		return int(b.Report.CreatedAt - a.Report.CreatedAt)
	})
	return paginateSlice(list, page, pageSize), int64(len(list)), nil
}

func (m *memStore) ListCases(_ context.Context, q api.CaseQuery) ([]api.ModerationCase, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.ModerationCase
	for _, c := range m.cases {
		if q.Status != "" && c.Status != q.Status {
			continue
		}
		if q.TargetType != "" && c.TargetType != q.TargetType {
			continue
		}
		if q.MinPriority > 0 && c.PriorityScore < q.MinPriority {
			continue
		}
		list = append(list, c)
	}
	slices.SortFunc(list, func(a, b api.ModerationCase) int {
		if q.Sort == "latest" {
			return int(b.UpdatedAt - a.UpdatedAt)
		}
		if a.PriorityScore != b.PriorityScore {
			return b.PriorityScore - a.PriorityScore
		}
		return int(b.UpdatedAt - a.UpdatedAt)
	})
	return paginateSlice(list, q.Page, q.PageSize), int64(len(list)), nil
}

func (m *memStore) GetCase(_ context.Context, caseID string) (api.ModerationCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cases[caseID]
	if !ok {
		return api.ModerationCase{}, api.ErrNotFound
	}
	return c, nil
}

func (m *memStore) GetCaseDetail(_ context.Context, caseID string) (api.CaseDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cases[caseID]
	if !ok {
		return api.CaseDetail{}, api.ErrNotFound
	}
	var reps []api.UserReport
	for _, r := range m.reports {
		if r.CaseID == caseID {
			reps = append(reps, r)
		}
	}
	var acts []api.ModerationAction
	for _, a := range m.actions {
		if a.CaseID == caseID {
			acts = append(acts, a)
		}
	}
	return api.CaseDetail{Case: c, Reports: reps, Actions: acts}, nil
}

func (m *memStore) ClaimCaseLease(_ context.Context, caseID, reviewerID string, leaseTTLMs, now int64) (api.ModerationCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cases[caseID]
	if !ok {
		return api.ModerationCase{}, api.ErrNotFound
	}
	if c.Status == api.CaseStatusResolved || c.Status == api.CaseStatusDismissed {
		return api.ModerationCase{}, api.ErrInvalidState
	}
	if c.LeasedBy != "" && c.LeasedBy != reviewerID && c.LeaseExpiresAt > now {
		return api.ModerationCase{}, api.ErrLeaseConflict
	}
	c.Status = api.CaseStatusInReview
	c.LeasedBy = reviewerID
	c.LeasedAt = now
	c.LeaseExpiresAt = now + leaseTTLMs
	c.UpdatedAt = now
	m.cases[caseID] = c
	return c, nil
}

func (m *memStore) ReleaseCaseLease(_ context.Context, caseID, reviewerID string, now int64) (api.ModerationCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cases[caseID]
	if !ok {
		return api.ModerationCase{}, api.ErrNotFound
	}
	if c.Status == api.CaseStatusResolved || c.Status == api.CaseStatusDismissed {
		return api.ModerationCase{}, api.ErrInvalidState
	}
	if c.LeasedBy != "" && c.LeasedBy != reviewerID && c.LeaseExpiresAt > now {
		return api.ModerationCase{}, api.ErrLeaseConflict
	}
	c.Status = api.CaseStatusOpen
	c.LeasedBy = ""
	c.LeasedAt = 0
	c.LeaseExpiresAt = 0
	c.UpdatedAt = now
	m.cases[caseID] = c
	return c, nil
}

func (m *memStore) ResolveCaseRecord(_ context.Context, caseID, reviewerID, decision, reason, violationClause string, now int64) (api.ModerationCase, []string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cases[caseID]
	if !ok {
		return api.ModerationCase{}, nil, api.ErrNotFound
	}
	if c.Status == api.CaseStatusResolved || c.Status == api.CaseStatusDismissed {
		return api.ModerationCase{}, nil, api.ErrInvalidState
	}
	if !strings.HasPrefix(reviewerID, "jury:") && c.LeasedBy != "" && c.LeasedBy != reviewerID && c.LeaseExpiresAt > now {
		return api.ModerationCase{}, nil, api.ErrLeaseConflict
	}
	if decision == api.DecisionDismiss {
		c.Status = api.CaseStatusDismissed
	} else {
		c.Status = api.CaseStatusResolved
	}
	c.Decision = decision
	c.ResolutionNote = reason
	c.ViolationClause = violationClause
	c.ResolvedBy = reviewerID
	c.ResolvedAt = now
	c.LeasedBy = ""
	c.LeasedAt = 0
	c.LeaseExpiresAt = 0
	c.UpdatedAt = now
	m.cases[caseID] = c

	seen := map[string]struct{}{}
	var reps []string
	for _, r := range m.reports {
		if r.CaseID == caseID && r.ReporterAccountID != "" {
			if _, dup := seen[r.ReporterAccountID]; !dup {
				seen[r.ReporterAccountID] = struct{}{}
				reps = append(reps, r.ReporterAccountID)
			}
		}
	}
	return c, reps, nil
}

func (m *memStore) RecordAction(_ context.Context, action api.ModerationAction) (api.ModerationAction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	action.ActionID = m.nextID("act")
	m.actions = append(m.actions, action)
	return action, nil
}

func (m *memStore) ListUnsampledResolvedCases(_ context.Context, reviewerAccountID string, limit int) ([]api.ModerationCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sampled := map[string]bool{}
	for _, qa := range m.qaSamples {
		sampled[qa.CaseID] = true
	}
	var out []api.ModerationCase
	for _, c := range m.cases {
		if c.Status != api.CaseStatusResolved && c.Status != api.CaseStatusDismissed {
			continue
		}
		if sampled[c.CaseID] {
			continue
		}
		if reviewerAccountID != "" && c.ResolvedBy != reviewerAccountID {
			continue
		}
		out = append(out, c)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memStore) InsertQASamples(_ context.Context, samples []api.QASample) ([]api.QASample, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var inserted []api.QASample
	for _, sp := range samples {
		dup := false
		for _, ex := range m.qaSamples {
			if ex.CaseID == sp.CaseID {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		sp.SampleID = m.nextID("qa")
		m.qaSamples[sp.SampleID] = sp
		inserted = append(inserted, sp)
	}
	return inserted, nil
}

func (m *memStore) ListQASamples(_ context.Context, q api.QASampleQuery) ([]api.QASample, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.QASample
	for _, s := range m.qaSamples {
		if q.Status != "" && s.Status != q.Status {
			continue
		}
		if q.OriginalReviewer != "" && s.OriginalReviewer != q.OriginalReviewer {
			continue
		}
		if q.Verdict != "" && s.Verdict != q.Verdict {
			continue
		}
		list = append(list, s)
	}
	return paginateSlice(list, q.Page, q.PageSize), int64(len(list)), nil
}

func (m *memStore) ReviewQASample(_ context.Context, sampleID, qaReviewerID, verdict, note string, now int64) (api.QASample, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.qaSamples[sampleID]
	if !ok {
		return api.QASample{}, api.ErrNotFound
	}
	if s.Status != api.QAStatusPending {
		return api.QASample{}, api.ErrInvalidState
	}
	s.Status = api.QAStatusReviewed
	s.Verdict = verdict
	s.QAReviewerID = qaReviewerID
	s.Note = note
	s.ReviewedAt = now
	m.qaSamples[sampleID] = s
	return s, nil
}

func (m *memStore) GetReviewerQAStats(_ context.Context, reviewerAccountID string) (api.ReviewerQAStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := api.ReviewerQAStats{ReviewerAccountID: reviewerAccountID}
	for _, s := range m.qaSamples {
		if reviewerAccountID != "" && s.OriginalReviewer != reviewerAccountID {
			continue
		}
		st.TotalSamples++
		if s.Status == api.QAStatusReviewed {
			st.ReviewedCount++
			if s.Verdict == api.QAVerdictAccurate {
				st.AccurateCount++
			} else if s.Verdict == api.QAVerdictOverturned {
				st.OverturnedCount++
			}
		}
	}
	if st.ReviewedCount > 0 {
		st.AccuracyRate = float64(st.AccurateCount) / float64(st.ReviewedCount)
	}
	return st, nil
}

// --- Capability Restrictions ---

func (m *memStore) UpsertCapabilityRestriction(_ context.Context, r api.CapabilityRestriction) (api.CapabilityRestriction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.RestrictionID = m.nextID("restr")
	r.RevokedAt = nil
	r.RevokedBy = ""
	m.restrictions[r.AccountID+":"+r.Capability] = r
	return r, nil
}

func (m *memStore) RevokeCapabilityRestriction(_ context.Context, accountID, capability, revokedBy string, now int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := accountID + ":" + capability
	r, ok := m.restrictions[key]
	if !ok || r.RevokedAt != nil {
		return false, nil
	}
	ts := now
	r.RevokedAt = &ts
	r.RevokedBy = revokedBy
	m.restrictions[key] = r
	return true, nil
}

func (m *memStore) GetActiveCapabilityRestriction(_ context.Context, accountID, capability string, now int64) (api.CapabilityRestriction, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.restrictions[accountID+":"+capability]
	if !ok || !r.IsActiveAt(now) {
		return api.CapabilityRestriction{}, false, nil
	}
	return r, true, nil
}

func (m *memStore) ListCapabilityRestrictions(_ context.Context, accountID string, includeExpired bool, now int64) ([]api.CapabilityRestriction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.CapabilityRestriction
	for _, r := range m.restrictions {
		if r.AccountID != accountID {
			continue
		}
		if !includeExpired && !r.IsActiveAt(now) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// --- Credit Score, Penalties, Appeals & Transparency ---

func (m *memStore) GetCreditScore(_ context.Context, accountID string, initialScore int) (api.CreditScore, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cs, ok := m.creditScores[accountID]; ok {
		return cs, nil
	}
	return api.CreditScore{AccountID: accountID, Score: initialScore}, nil
}

func (m *memStore) ApplyCreditDelta(_ context.Context, accountID string, uid int64, delta, initialScore, minScore, maxScore int, reason, refType, refID, actorID string, markPenalty, markRecovery bool, now int64) (api.CreditScore, api.CreditLedgerEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cs, ok := m.creditScores[accountID]
	if !ok {
		cs = api.CreditScore{AccountID: accountID, UID: uid, Score: initialScore}
	}
	next := cs.Score + delta
	if next < minScore {
		next = minScore
	}
	if next > maxScore {
		next = maxScore
	}
	eff := next - cs.Score
	cs.Score = next
	if markPenalty {
		cs.LastPenaltyAt = now
	}
	if markRecovery {
		cs.LastRecoveryAt = now
	}
	cs.UpdatedAt = now
	m.creditScores[accountID] = cs
	entry := api.CreditLedgerEntry{
		LedgerID:       m.nextID("led"),
		AccountID:      accountID,
		UID:            cs.UID,
		Delta:          eff,
		BalanceAfter:   next,
		Reason:         reason,
		RefType:        refType,
		RefID:          refID,
		ActorAccountID: actorID,
		CreatedAt:      now,
	}
	m.creditLedger = append(m.creditLedger, entry)
	return cs, entry, nil
}

func (m *memStore) ListCreditLedger(_ context.Context, accountID string, page, pageSize int) ([]api.CreditLedgerEntry, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.CreditLedgerEntry
	for _, e := range m.creditLedger {
		if e.AccountID == accountID {
			list = append(list, e)
		}
	}
	slices.Reverse(list)
	return paginateSlice(list, page, pageSize), int64(len(list)), nil
}

func (m *memStore) CreatePenaltyNotice(_ context.Context, p api.PenaltyNotice) (api.PenaltyNotice, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p.PenaltyID = m.nextID("pen")
	m.penalties[p.PenaltyID] = p
	return p, nil
}

func (m *memStore) GetPenaltyNotice(_ context.Context, penaltyID string) (api.PenaltyNotice, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.penalties[penaltyID]
	if !ok {
		return api.PenaltyNotice{}, api.ErrNotFound
	}
	return p, nil
}

func (m *memStore) ListPenaltyNotices(_ context.Context, accountID string, page, pageSize int) ([]api.PenaltyNotice, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.PenaltyNotice
	for _, p := range m.penalties {
		if p.AccountID == accountID {
			list = append(list, p)
		}
	}
	return paginateSlice(list, page, pageSize), int64(len(list)), nil
}

func (m *memStore) UpdatePenaltyStatus(_ context.Context, penaltyID, status string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.penalties[penaltyID]
	if !ok {
		return api.ErrNotFound
	}
	p.Status = status
	p.UpdatedAt = now
	m.penalties[penaltyID] = p
	return nil
}

func (m *memStore) CountActivePenalties(_ context.Context, accountID string, now int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, p := range m.penalties {
		if p.AccountID != accountID || p.Status != api.PenaltyStatusActive {
			continue
		}
		if p.RestrictionExpiresAt != nil && *p.RestrictionExpiresAt > 0 && *p.RestrictionExpiresAt <= now {
			continue
		}
		count++
	}
	return count, nil
}

func (m *memStore) CreateAppeal(_ context.Context, a api.ModerationAppeal) (api.ModerationAppeal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ex := range m.appeals {
		if ex.PenaltyID == a.PenaltyID {
			return api.ModerationAppeal{}, api.ErrDuplicateAppeal
		}
	}
	a.AppealID = m.nextID("app")
	m.appeals[a.AppealID] = a
	return a, nil
}

func (m *memStore) GetAppeal(_ context.Context, appealID string) (api.ModerationAppeal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.appeals[appealID]
	if !ok {
		return api.ModerationAppeal{}, api.ErrNotFound
	}
	return a, nil
}

func (m *memStore) ListMyAppeals(_ context.Context, accountID string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.ModerationAppeal
	for _, a := range m.appeals {
		if a.AccountID == accountID {
			list = append(list, a)
		}
	}
	return paginateSlice(list, page, pageSize), int64(len(list)), nil
}

func (m *memStore) ListAdminAppeals(_ context.Context, status string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []api.ModerationAppeal
	for _, a := range m.appeals {
		if status != "" && a.Status != status {
			continue
		}
		list = append(list, a)
	}
	return paginateSlice(list, page, pageSize), int64(len(list)), nil
}

func (m *memStore) ResolveAppealRecord(_ context.Context, appealID, reviewerID, status, note string, now int64) (api.ModerationAppeal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.appeals[appealID]
	if !ok {
		return api.ModerationAppeal{}, api.ErrNotFound
	}
	if a.Status != api.AppealStatusPending {
		return api.ModerationAppeal{}, api.ErrInvalidState
	}
	a.Status = status
	a.ReviewerID = reviewerID
	a.ResolutionNote = note
	a.ReviewedAt = now
	m.appeals[appealID] = a
	return a, nil
}

func (m *memStore) AggregateMonthlyTransparency(_ context.Context, month string, startMs, endMs int64) (api.MonthlyTransparencyReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inRange := func(ts int64) bool { return ts >= startMs && ts < endMs }
	rep := api.MonthlyTransparencyReport{
		Month:                              month,
		ResolvedByCategory:                 map[string]int64{},
		ResolvedByDecision:                 map[string]int64{},
		CapabilityRestrictionsByCapability: map[string]int64{},
	}
	for _, r := range m.reports {
		if inRange(r.CreatedAt) {
			rep.TotalReports++
		}
	}
	for _, c := range m.cases {
		if (c.Status == api.CaseStatusResolved || c.Status == api.CaseStatusDismissed) && inRange(c.ResolvedAt) {
			if c.Status == api.CaseStatusDismissed {
				rep.DismissedCases++
			} else {
				rep.ResolvedCases++
			}
			if c.Decision != "" {
				rep.ResolvedByDecision[c.Decision]++
			}
			for cat, cnt := range c.ReasonCounts {
				rep.ResolvedByCategory[cat] += cnt
			}
		}
	}
	for _, r := range m.restrictions {
		if inRange(r.IssuedAt) {
			rep.CapabilityRestrictionsIssued++
			rep.CapabilityRestrictionsByCapability[r.Capability]++
		}
	}
	for _, jc := range m.juryCases {
		if jc.Status == api.JuryCaseSettled && inRange(jc.SettledAt) {
			rep.JuryCasesSettled++
			if jc.FinalVerdict == api.JuryVerdictViolation {
				rep.JuryViolationCount++
			} else if jc.FinalVerdict == api.JuryVerdictNoViolation {
				rep.JuryNoViolationCount++
			}
		}
	}
	for _, a := range m.appeals {
		if (a.Status == api.AppealStatusApproved || a.Status == api.AppealStatusRejected) && inRange(a.ReviewedAt) {
			rep.AppealsReviewed++
			if a.Status == api.AppealStatusApproved {
				rep.AppealsApproved++
			}
		}
	}
	if rep.AppealsReviewed > 0 {
		rep.AppealOverturnRate = float64(rep.AppealsApproved) / float64(rep.AppealsReviewed)
	}
	for _, n := range m.notes {
		if n.Status == api.NoteStatusHelpful && inRange(n.PublishedAt) {
			rep.CommunityNotesPublished++
		}
	}
	return rep, nil
}

// --- Discipline Jury ---

func (m *memStore) UpsertJuryMember(_ context.Context, member api.JuryMember) (api.JuryMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ex, ok := m.juryMembers[member.AccountID]; ok {
		ex.Status = member.Status
		ex.UpdatedAt = member.UpdatedAt
		m.juryMembers[member.AccountID] = ex
		return ex, nil
	}
	m.juryMembers[member.AccountID] = member
	return member, nil
}

func (m *memStore) GetJuryMember(_ context.Context, accountID string) (api.JuryMember, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	jm, ok := m.juryMembers[accountID]
	return jm, ok, nil
}

func (m *memStore) CreateJuryCase(_ context.Context, jc api.JuryCase) (api.JuryCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	jc.JuryCaseID = m.nextID("jcase")
	m.juryCases[jc.JuryCaseID] = jc
	return jc, nil
}

func (m *memStore) GetJuryCase(_ context.Context, juryCaseID string) (api.JuryCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	jc, ok := m.juryCases[juryCaseID]
	if !ok {
		return api.JuryCase{}, api.ErrNotFound
	}
	return jc, nil
}

func (m *memStore) ListOpenJuryCasesForJuror(_ context.Context, jurorAccountID string, limit int) ([]api.JuryCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	voted := map[string]bool{}
	for _, v := range m.juryVotes {
		if v.JurorAccountID == jurorAccountID {
			voted[v.JuryCaseID] = true
		}
	}
	var out []api.JuryCase
	for _, jc := range m.juryCases {
		if jc.Status != api.JuryCaseOpen || jc.SubjectAccountID == jurorAccountID || voted[jc.JuryCaseID] {
			continue
		}
		if slices.Contains(jc.ReporterAccountIDs, jurorAccountID) {
			continue
		}
		out = append(out, jc)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memStore) RecordJuryVote(_ context.Context, vote api.JuryVote) (api.JuryVote, api.JuryCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	jc, ok := m.juryCases[vote.JuryCaseID]
	if !ok {
		return api.JuryVote{}, api.JuryCase{}, api.ErrNotFound
	}
	if jc.Status != api.JuryCaseOpen {
		return api.JuryVote{}, api.JuryCase{}, api.ErrInvalidState
	}
	for _, ex := range m.juryVotes {
		if ex.JuryCaseID == vote.JuryCaseID && ex.JurorAccountID == vote.JurorAccountID {
			return api.JuryVote{}, api.JuryCase{}, api.ErrAlreadyVoted
		}
	}
	vote.VoteID = m.nextID("jvote")
	m.juryVotes = append(m.juryVotes, vote)
	jc.TotalVotes++
	switch vote.Verdict {
	case api.JuryVerdictViolation:
		jc.ViolationVotes++
	case api.JuryVerdictNoViolation:
		jc.NoViolationVotes++
	case api.JuryVerdictAbstain:
		jc.AbstainVotes++
	}
	m.juryCases[jc.JuryCaseID] = jc
	if jm, ok := m.juryMembers[vote.JurorAccountID]; ok {
		jm.TotalVotes++
		m.juryMembers[vote.JurorAccountID] = jm
	}
	return vote, jc, nil
}

func (m *memStore) TrySettleJuryCase(_ context.Context, juryCaseID, finalVerdict string, now int64) (api.JuryCase, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	jc, ok := m.juryCases[juryCaseID]
	if !ok || jc.Status != api.JuryCaseOpen {
		return api.JuryCase{}, false, nil
	}
	jc.Status = api.JuryCaseSettled
	jc.FinalVerdict = finalVerdict
	jc.SettledAt = now
	m.juryCases[juryCaseID] = jc
	return jc, true, nil
}

func (m *memStore) RecordJurorConsensusOutcome(_ context.Context, juryCaseID, finalVerdict string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.juryVotes {
		if v.JuryCaseID == juryCaseID && v.Verdict == finalVerdict {
			if jm, ok := m.juryMembers[v.JurorAccountID]; ok {
				jm.ConsensusVotes++
				jm.UpdatedAt = now
				m.juryMembers[v.JurorAccountID] = jm
			}
		}
	}
	return nil
}

// --- Community Notes ---

func (m *memStore) CreateCommunityNote(_ context.Context, note api.CommunityNote) (api.CommunityNote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	note.NoteID = m.nextID("note")
	m.notes[note.NoteID] = note
	return note, nil
}

func (m *memStore) GetCommunityNote(_ context.Context, noteID string) (api.CommunityNote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.notes[noteID]
	if !ok {
		return api.CommunityNote{}, api.ErrNotFound
	}
	return n, nil
}

func (m *memStore) ListCommunityNotes(_ context.Context, targetType, targetRef string, includePending bool) ([]api.CommunityNote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.CommunityNote
	for _, n := range m.notes {
		if n.TargetType != targetType || n.TargetRef != targetRef {
			continue
		}
		if n.Status == api.NoteStatusHelpful || (includePending && n.Status == api.NoteStatusNeedsMoreRatings) {
			out = append(out, n)
		}
	}
	return out, nil
}

func (m *memStore) CreateCommunityNoteRating(_ context.Context, rating api.CommunityNoteRating) (api.CommunityNoteRating, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ex := range m.noteRatings {
		if ex.NoteID == rating.NoteID && ex.RaterAccountID == rating.RaterAccountID {
			return api.CommunityNoteRating{}, api.ErrAlreadyRated
		}
	}
	rating.RatingID = m.nextID("nrate")
	m.noteRatings = append(m.noteRatings, rating)
	return rating, nil
}

func (m *memStore) ListRatingsForNote(_ context.Context, noteID string) ([]api.CommunityNoteRating, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.CommunityNoteRating
	for _, r := range m.noteRatings {
		if r.NoteID == noteID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memStore) ListRecentCommunityNoteRatings(_ context.Context, limit int) ([]api.CommunityNoteRating, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.Clone(m.noteRatings)
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

func (m *memStore) UpdateCommunityNoteConsensus(_ context.Context, note api.CommunityNote) (api.CommunityNote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.notes[note.NoteID]; !ok {
		return api.CommunityNote{}, api.ErrNotFound
	}
	m.notes[note.NoteID] = note
	return note, nil
}

// --- Export & Cleanup ---

func (m *memStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var b api.ExportBundle
	for _, r := range m.reports {
		if r.ReporterAccountID == accountID {
			b.Reports = append(b.Reports, r)
		}
	}
	for _, r := range m.restrictions {
		if r.AccountID == accountID {
			b.Restrictions = append(b.Restrictions, r)
		}
	}
	if cs, ok := m.creditScores[accountID]; ok {
		b.CreditScore = cs
	} else {
		b.CreditScore = api.CreditScore{AccountID: accountID, Score: 100}
	}
	for _, e := range m.creditLedger {
		if e.AccountID == accountID {
			b.CreditLedger = append(b.CreditLedger, e)
		}
	}
	for _, p := range m.penalties {
		if p.AccountID == accountID {
			b.Penalties = append(b.Penalties, p)
		}
	}
	for _, a := range m.appeals {
		if a.AccountID == accountID {
			b.Appeals = append(b.Appeals, a)
		}
	}
	if jm, ok := m.juryMembers[accountID]; ok {
		cp := jm
		b.JuryMember = &cp
	}
	for _, v := range m.juryVotes {
		if v.JurorAccountID == accountID {
			b.JuryVotes = append(b.JuryVotes, v)
		}
	}
	for _, n := range m.notes {
		if n.AuthorAccountID == accountID {
			b.Notes = append(b.Notes, n)
		}
	}
	for _, r := range m.noteRatings {
		if r.RaterAccountID == accountID {
			b.NoteRatings = append(b.NoteRatings, r)
		}
	}
	return b, nil
}

func (m *memStore) CleanupAccountData(_ context.Context, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.reports {
		if r.ReporterAccountID == accountID {
			r.ReporterAccountID = "anonymized"
			r.Description = ""
			m.reports[id] = r
		}
	}
	for k, r := range m.restrictions {
		if r.AccountID == accountID {
			delete(m.restrictions, k)
		}
	}
	delete(m.creditScores, accountID)
	delete(m.juryMembers, accountID)
	return nil
}

func paginateSlice[T any](items []T, page, pageSize int) []T {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= len(items) {
		return []T{}
	}
	end := min(start+pageSize, len(items))
	return items[start:end]
}

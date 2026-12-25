package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

func (h Handlers) listContests(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"startAt", "createdAt"}, "startAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !api.ValidContestStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListContests(r.Context(), api.ListContestsQuery{
		Status:   status,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]ContestData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toContestData(row))
	}
	h.Responder.OK(w, r, items, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) getContest(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	if contestID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	contest, err := h.Store.GetContest(r.Context(), contestID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	topEntries, _, err := h.Store.ListContestEntries(r.Context(), api.ListContestEntriesQuery{
		ContestID: contest.ID,
		Page:      1,
		PageSize:  10,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	board := make([]ContestEntryData, 0, len(topEntries))
	for _, e := range topEntries {
		board = append(board, toContestEntryData(e))
	}
	h.Responder.OK(w, r, ContestDetailData{
		Contest:     toContestData(contest),
		Leaderboard: board,
	})
}

func (h Handlers) listContestEntries(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	if contestID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"finalScore", "rank"}, "finalScore", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListContestEntries(r.Context(), api.ListContestEntriesQuery{
		ContestID: contestID,
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]ContestEntryData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toContestEntryData(row))
	}
	h.Responder.OK(w, r, items, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) submitContestEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	if contestID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
		return
	}
	var in SubmitContestEntryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}

	workType := api.NormalizeSlug(in.WorkType)
	workRef := strings.TrimSpace(in.WorkRef)
	workTitle := strings.TrimSpace(in.WorkTitle)
	if workType == "" || workRef == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}

	// When optional space.work-lookup@1 is wired, verify referenced work existence and ownership.
	if h.Works != nil {
		work, found, err := h.Works.ResolveWork(r.Context(), p.AccountID, workType, workRef)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "operations.work_not_found")
			return
		}
		if work.AuthorAccountID != "" && work.AuthorAccountID != p.AccountID {
			h.writeErr(w, r, http.StatusForbidden, "operations.work_ownership_mismatch")
			return
		}
		if workTitle == "" {
			workTitle = work.Title
		}
	}

	entry, err := h.Store.SubmitContestEntry(r.Context(), api.SubmitContestEntryInput{
		ContestID:        contestID,
		WorkType:         workType,
		WorkRef:          workRef,
		WorkTitle:        workTitle,
		MatchedTags:      in.Tags,
		AuthorAccountID:  p.AccountID,
		AuthorUID:        p.UID,
		EnrollmentSource: api.EnrollmentSourceManual,
		PopularityScore:  in.PopularityScore,
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toContestEntryData(entry))
}

func (h Handlers) adminCreateContest(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateContestRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	created, err := h.Store.CreateContest(r.Context(), api.Contest{
		Slug:               in.Slug,
		Title:              in.Title,
		Description:        in.Description,
		CoverURL:           in.CoverURL,
		TagNames:           in.TagNames,
		Status:             in.Status,
		StartAt:            in.StartAt,
		EndAt:              in.EndAt,
		JudgeWeightPercent: in.JudgeWeightPercent,
		PrizePoolCoins:     in.PrizePoolCoins,
		RewardTiers:        toRewardTiersAPI(in.RewardTiers),
		UpdatedAt:          h.nowMillis(),
		UpdatedBy:          p.AccountID,
	})
	event := audit.Event{
		Action:  audit.Define("operations.contest.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("contest", created.ID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrContestSlugTaken) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; contest creation already committed.
	h.Responder.Created(w, r, toContestData(created))
}

func (h Handlers) adminUpdateContest(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	if contestID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
		return
	}
	var in UpdateContestRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	updated, err := h.Store.UpdateContest(r.Context(), contestID, api.ContestPatch{
		Title:              in.Title,
		Description:        in.Description,
		CoverURL:           in.CoverURL,
		TagNames:           in.TagNames,
		TagNamesSet:        in.TagNames != nil,
		Status:             in.Status,
		StartAt:            in.StartAt,
		EndAt:              in.EndAt,
		JudgeWeightPercent: in.JudgeWeightPercent,
		PrizePoolCoins:     in.PrizePoolCoins,
		RewardTiers:        toRewardTiersAPI(in.RewardTiers),
		RewardTiersSet:     in.RewardTiers != nil,
		UpdatedAt:          h.nowMillis(),
		UpdatedBy:          p.AccountID,
	})
	event := audit.Event{
		Action:  audit.Define("operations.contest.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("contest", contestID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrContestNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; contest update already committed.
	h.Responder.OK(w, r, toContestData(updated))
}

func (h Handlers) adminSyncContestEntries(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	if contestID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
		return
	}
	var in SyncContestEntriesRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	requireTagMatch := true
	if in.RequireTagMatch != nil {
		requireTagMatch = *in.RequireTagMatch
	}
	cands := make([]api.SyncContestCandidate, 0, len(in.Candidates))
	for _, c := range in.Candidates {
		cands = append(cands, api.SyncContestCandidate{
			WorkType:        c.WorkType,
			WorkRef:         c.WorkRef,
			WorkTitle:       c.WorkTitle,
			AuthorAccountID: c.AuthorAccountID,
			AuthorUID:       c.AuthorUID,
			Tags:            c.Tags,
			PopularityScore: c.PopularityScore,
		})
	}
	autoDiscovered := false
	if len(cands) == 0 {
		contest, getErr := h.Store.GetContest(r.Context(), contestID)
		if getErr != nil {
			h.writeStoreErr(w, r, getErr)
			return
		}
		if contest.Status != api.ContestStatusOpen && contest.Status != api.ContestStatusJudging {
			h.writeStoreErr(w, r, api.ErrContestInvalidStatus)
			return
		}
		autoDiscovered = true
		if h.SearchIndex != nil && h.SearchIndex.Enabled() {
			var queries []string
			if len(contest.TagNames) > 0 {
				queries = contest.TagNames
			} else if !requireTagMatch {
				queries = []string{""}
			}
			seen := make(map[string]bool)
			var pubFrom, pubTo *int64
			if contest.StartAt > 0 {
				v := contest.StartAt
				pubFrom = &v
			}
			if contest.EndAt > 0 {
				v := contest.EndAt
				pubTo = &v
			}
			for _, tag := range queries {
				sr, searchErr := h.SearchIndex.Search(r.Context(), search.Query{
					Keyword:       tag,
					PublishedFrom: pubFrom,
					PublishedTo:   pubTo,
					SortBy:        "views",
					Page:          1,
					PageSize:      50,
				})
				if searchErr != nil {
					continue
				}
				for _, hit := range sr.Hits {
					if len(cands) >= api.MaxSyncBatchSize {
						break
					}
					workType := api.NormalizeSlug(hit.Kind)
					workRef := strings.TrimSpace(hit.ID)
					if workType == "" || workRef == "" {
						continue
					}
					key := workType + ":" + workRef
					if seen[key] {
						continue
					}
					seen[key] = true
					authorAccountID := ""
					workTitle := strings.TrimSpace(hit.Title)
					if h.Works != nil {
						if resolved, ok, resErr := h.Works.ResolveWork(r.Context(), "", workType, workRef); resErr == nil && ok {
							if resolved.AuthorAccountID != "" {
								authorAccountID = resolved.AuthorAccountID
							}
							if workTitle == "" {
								workTitle = resolved.Title
							}
						}
					}
					if authorAccountID == "" && hit.AuthorUID > 0 {
						authorAccountID = fmt.Sprintf("uid:%d", hit.AuthorUID)
					}
					if authorAccountID == "" {
						continue
					}
					tags := []string{}
					if tag != "" {
						tags = []string{tag}
					}
					popScore := hit.Score
					if popScore < 0 {
						popScore = 0
					}
					cands = append(cands, api.SyncContestCandidate{
						WorkType:        workType,
						WorkRef:         workRef,
						WorkTitle:       workTitle,
						AuthorAccountID: authorAccountID,
						AuthorUID:       hit.AuthorUID,
						Tags:            tags,
						PopularityScore: popScore,
					})
				}
			}
		}
		if len(cands) == 0 {
			_ = audit.Emit(r.Context(), h.Audit, audit.Event{
				Action:  audit.Define("operations.contest.sync_entries"),
				Actor:   audit.UUID(p.AccountID),
				Object:  audit.Ref("contest", contestID),
				Outcome: audit.Succeeded,
			})
			h.Responder.OK(w, r, SyncContestEntriesData{
				ContestID:      contest.ID,
				AutoDiscovered: true,
				Entries:        []ContestEntryData{},
			})
			return
		}
	}
	res, err := h.Store.SyncContestEntries(r.Context(), api.SyncContestEntriesInput{
		ContestID:        contestID,
		Candidates:       cands,
		RequireTagMatch:  requireTagMatch,
		UpdatePopularity: in.UpdatePopularity,
		AdminAccountID:   p.AccountID,
		Now:              h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("operations.contest.sync_entries"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("contest", contestID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrContestNotFound) || errors.Is(err, api.ErrContestInvalidStatus) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; contest entry sync already committed.
	entries := make([]ContestEntryData, 0, len(res.Entries))
	for _, e := range res.Entries {
		entries = append(entries, toContestEntryData(e))
	}
	h.Responder.OK(w, r, SyncContestEntriesData{
		ContestID:      res.ContestID,
		AutoDiscovered: autoDiscovered,
		Enrolled:       res.Enrolled,
		Updated:        res.Updated,
		Skipped:        res.Skipped,
		Entries:        entries,
	})
}

func (h Handlers) adminScoreContestEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	entryID := strings.TrimSpace(r.PathValue("entryId"))
	if contestID == "" || entryID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_entry_not_found")
		return
	}
	var in ScoreContestEntryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	scored, err := h.Store.ScoreContestEntry(r.Context(), api.ScoreContestEntryInput{
		ContestID:       contestID,
		EntryID:         entryID,
		JudgeScore:      in.JudgeScore,
		PopularityScore: in.PopularityScore,
		JudgeAccountID:  p.AccountID,
		Now:             h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("operations.contest.score_entry"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("contest_entry", entryID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrContestNotFound) || errors.Is(err, api.ErrContestEntryNotFound) || errors.Is(err, api.ErrContestInvalidStatus) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; judge score already committed.
	h.Responder.OK(w, r, toContestEntryData(scored))
}

func (h Handlers) adminSettleContest(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	if contestID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	outcome, err := h.Store.SettleContest(r.Context(), contestID, p.AccountID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("operations.contest.settle"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("contest", contestID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrContestNotFound) || errors.Is(err, api.ErrContestInvalidStatus) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; contest settlement already committed.
	rewards := make([]ContestRewardData, 0, len(outcome.Rewards))
	for _, rw := range outcome.Rewards {
		rewards = append(rewards, toContestRewardData(rw))
	}
	h.Responder.OK(w, r, SettleContestData{
		ContestID:        outcome.ContestID,
		Status:           outcome.Status,
		RankedCount:      outcome.RankedCount,
		NewlyIssued:      outcome.NewlyIssued,
		AlreadyIssued:    outcome.AlreadyIssued,
		TotalCoinsIssued: outcome.TotalCoinsIssued,
		SettledAt:        outcome.SettledAt,
		Rewards:          rewards,
	})
}

func (h Handlers) adminListContestRewards(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	contestID := strings.TrimSpace(r.PathValue("contestId"))
	if contestID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, err := h.Store.ListContestRewards(r.Context(), contestID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]ContestRewardData, 0, len(rows))
	for _, rw := range rows {
		items = append(items, toContestRewardData(rw))
	}
	h.Responder.OK(w, r, items)
}

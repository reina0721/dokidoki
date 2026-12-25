package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/domain"
)

// --- 1. Placement DTOs ---

type PlacementData struct {
	ID                string `json:"id"`
	Kind              string `json:"kind"`
	PartitionID       string `json:"partitionId,omitempty"`
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle,omitempty"`
	ImageURL          string `json:"imageUrl,omitempty"`
	LinkURL           string `json:"linkUrl,omitempty"`
	Priority          int    `json:"priority"`
	Locale            string `json:"locale"`
	Enabled           bool   `json:"enabled"`
	StartAt           int64  `json:"startAt"`
	EndAt             int64  `json:"endAt"`
	Dismissible       bool   `json:"dismissible"`
	FrequencyCapHours int    `json:"frequencyCapHours"`
	UpdatedAt         int64  `json:"updatedAt"`
	UpdatedBy         string `json:"updatedBy,omitempty"`
}

type CreatePlacementRequest struct {
	Kind              string `json:"kind"`
	PartitionID       string `json:"partitionId"`
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle"`
	ImageURL          string `json:"imageUrl"`
	LinkURL           string `json:"linkUrl"`
	Priority          int    `json:"priority"`
	Locale            string `json:"locale"`
	Enabled           *bool  `json:"enabled"`
	StartAt           int64  `json:"startAt"`
	EndAt             int64  `json:"endAt"`
	Dismissible       *bool  `json:"dismissible"`
	FrequencyCapHours int    `json:"frequencyCapHours"`
}

type UpdatePlacementRequest struct {
	Kind              *string `json:"kind"`
	PartitionID       *string `json:"partitionId"`
	Title             *string `json:"title"`
	Subtitle          *string `json:"subtitle"`
	ImageURL          *string `json:"imageUrl"`
	LinkURL           *string `json:"linkUrl"`
	Priority          *int    `json:"priority"`
	Locale            *string `json:"locale"`
	Enabled           *bool   `json:"enabled"`
	StartAt           *int64  `json:"startAt"`
	EndAt             *int64  `json:"endAt"`
	Dismissible       *bool   `json:"dismissible"`
	FrequencyCapHours *int    `json:"frequencyCapHours"`
}

func toPlacementData(p api.Placement, includeAdminMeta bool) PlacementData {
	d := PlacementData{
		ID:                p.ID,
		Kind:              p.Kind,
		PartitionID:       p.PartitionID,
		Title:             p.Title,
		Subtitle:          p.Subtitle,
		ImageURL:          p.ImageURL,
		LinkURL:           p.LinkURL,
		Priority:          p.Priority,
		Locale:            p.Locale,
		Enabled:           p.Enabled,
		StartAt:           p.StartAt,
		EndAt:             p.EndAt,
		Dismissible:       p.Dismissible,
		FrequencyCapHours: p.FrequencyCapHours,
		UpdatedAt:         p.UpdatedAt,
	}
	if includeAdminMeta {
		d.UpdatedBy = p.UpdatedBy
	}
	return d
}

// --- 2. Contest DTOs ---

type RewardTierData struct {
	RankFrom  int    `json:"rankFrom"`
	RankTo    int    `json:"rankTo"`
	Coins     int64  `json:"coins"`
	BadgeCode string `json:"badgeCode,omitempty"`
	Title     string `json:"title,omitempty"`
}

type ContestData struct {
	ID                     string           `json:"id"`
	Slug                   string           `json:"slug"`
	Title                  string           `json:"title"`
	Description            string           `json:"description"`
	CoverURL               string           `json:"coverUrl,omitempty"`
	TagNames               []string         `json:"tagNames"`
	Status                 string           `json:"status"`
	StartAt                int64            `json:"startAt"`
	EndAt                  int64            `json:"endAt"`
	JudgeWeightPercent     int              `json:"judgeWeightPercent"`
	PopularityWeightPercent int             `json:"popularityWeightPercent"`
	PrizePoolCoins         int64            `json:"prizePoolCoins"`
	RewardTiers            []RewardTierData `json:"rewardTiers"`
	EntryCount             int64            `json:"entryCount"`
	UpdatedAt              int64            `json:"updatedAt"`
	SettledAt              int64            `json:"settledAt,omitempty"`
}

type ContestDetailData struct {
	Contest     ContestData        `json:"contest"`
	Leaderboard []ContestEntryData `json:"leaderboard"`
}

type ContestEntryData struct {
	ID               string   `json:"id"`
	ContestID        string   `json:"contestId"`
	WorkType         string   `json:"workType"`
	WorkRef          string   `json:"workRef"`
	WorkTitle        string   `json:"workTitle,omitempty"`
	MatchedTags      []string `json:"matchedTags"`
	AuthorAccountID  string   `json:"authorAccountId"`
	AuthorUID        int64    `json:"authorUid"`
	EnrollmentSource string   `json:"enrollmentSource"`
	PopularityScore  float64  `json:"popularityScore"`
	JudgeScore       float64  `json:"judgeScore"`
	FinalScore       float64  `json:"finalScore"`
	Rank             int      `json:"rank"`
	RewardStatus     string   `json:"rewardStatus"`
	SubmittedAt      int64    `json:"submittedAt"`
	UpdatedAt        int64    `json:"updatedAt"`
}

type CreateContestRequest struct {
	Slug               string           `json:"slug"`
	Title              string           `json:"title"`
	Description        string           `json:"description"`
	CoverURL           string           `json:"coverUrl"`
	TagNames           []string         `json:"tagNames"`
	Status             string           `json:"status"`
	StartAt            int64            `json:"startAt"`
	EndAt              int64            `json:"endAt"`
	JudgeWeightPercent int              `json:"judgeWeightPercent"`
	PrizePoolCoins     int64            `json:"prizePoolCoins"`
	RewardTiers        []RewardTierData `json:"rewardTiers"`
}

type UpdateContestRequest struct {
	Title              *string          `json:"title"`
	Description        *string          `json:"description"`
	CoverURL           *string          `json:"coverUrl"`
	TagNames           []string         `json:"tagNames"`
	Status             *string          `json:"status"`
	StartAt            *int64           `json:"startAt"`
	EndAt              *int64           `json:"endAt"`
	JudgeWeightPercent *int             `json:"judgeWeightPercent"`
	PrizePoolCoins     *int64           `json:"prizePoolCoins"`
	RewardTiers        []RewardTierData `json:"rewardTiers"`
}

type SubmitContestEntryRequest struct {
	WorkType        string   `json:"workType"`
	WorkRef         string   `json:"workRef"`
	WorkTitle       string   `json:"workTitle"`
	Tags            []string `json:"tags"`
	PopularityScore float64  `json:"popularityScore"`
}

type SyncContestCandidateRequest struct {
	WorkType        string   `json:"workType"`
	WorkRef         string   `json:"workRef"`
	WorkTitle       string   `json:"workTitle"`
	AuthorAccountID string   `json:"authorAccountId"`
	AuthorUID       int64    `json:"authorUid"`
	Tags            []string `json:"tags"`
	PopularityScore float64  `json:"popularityScore"`
}

type SyncContestEntriesRequest struct {
	Candidates       []SyncContestCandidateRequest `json:"candidates"`
	RequireTagMatch  *bool                         `json:"requireTagMatch"`
	UpdatePopularity bool                          `json:"updatePopularity"`
}

type SyncContestEntriesData struct {
	ContestID      string             `json:"contestId"`
	AutoDiscovered bool               `json:"autoDiscovered,omitempty"`
	Enrolled       int                `json:"enrolled"`
	Updated        int                `json:"updated"`
	Skipped        int                `json:"skipped"`
	Entries        []ContestEntryData `json:"entries"`
}

type ScoreContestEntryRequest struct {
	JudgeScore      float64  `json:"judgeScore"`
	PopularityScore *float64 `json:"popularityScore"`
}

type ContestRewardData struct {
	ID           string `json:"id"`
	ContestID    string `json:"contestId"`
	EntryID      string `json:"entryId"`
	AccountID    string `json:"accountId"`
	UID          int64  `json:"uid"`
	Rank         int    `json:"rank"`
	TierTitle    string `json:"tierTitle,omitempty"`
	Coins        int64  `json:"coins"`
	BadgeCode    string `json:"badgeCode,omitempty"`
	CoinTxID     string `json:"coinTxId,omitempty"`
	CoinEntryID  string `json:"coinEntryId,omitempty"`
	CreditStatus string `json:"creditStatus"`
	IssuedAt     int64  `json:"issuedAt"`
	IssuedBy     string `json:"issuedBy,omitempty"`
}

type SettleContestData struct {
	ContestID        string              `json:"contestId"`
	Status           string              `json:"status"`
	RankedCount      int                 `json:"rankedCount"`
	NewlyIssued      int                 `json:"newlyIssued"`
	AlreadyIssued    int                 `json:"alreadyIssued"`
	TotalCoinsIssued int64               `json:"totalCoinsIssued"`
	SettledAt        int64               `json:"settledAt"`
	Rewards          []ContestRewardData `json:"rewards"`
}

func toRewardTiersAPI(in []RewardTierData) []api.RewardTier {
	out := make([]api.RewardTier, 0, len(in))
	for _, t := range in {
		out = append(out, api.RewardTier{
			RankFrom:  t.RankFrom,
			RankTo:    t.RankTo,
			Coins:     t.Coins,
			BadgeCode: t.BadgeCode,
			Title:     t.Title,
		})
	}
	return out
}

func toContestData(c api.Contest) ContestData {
	tags := c.TagNames
	if tags == nil {
		tags = []string{}
	}
	tiers := make([]RewardTierData, 0, len(c.RewardTiers))
	for _, t := range c.RewardTiers {
		tiers = append(tiers, RewardTierData{
			RankFrom:  t.RankFrom,
			RankTo:    t.RankTo,
			Coins:     t.Coins,
			BadgeCode: t.BadgeCode,
			Title:     t.Title,
		})
	}
	return ContestData{
		ID:                      c.ID,
		Slug:                    c.Slug,
		Title:                   c.Title,
		Description:             c.Description,
		CoverURL:                c.CoverURL,
		TagNames:                tags,
		Status:                  c.Status,
		StartAt:                 c.StartAt,
		EndAt:                   c.EndAt,
		JudgeWeightPercent:      c.JudgeWeightPercent,
		PopularityWeightPercent: 100 - c.JudgeWeightPercent,
		PrizePoolCoins:          c.PrizePoolCoins,
		RewardTiers:             tiers,
		EntryCount:              c.EntryCount,
		UpdatedAt:               c.UpdatedAt,
		SettledAt:               c.SettledAt,
	}
}

func toContestEntryData(e api.ContestEntry) ContestEntryData {
	matched := e.MatchedTags
	if matched == nil {
		matched = []string{}
	}
	return ContestEntryData{
		ID:               e.ID,
		ContestID:        e.ContestID,
		WorkType:         e.WorkType,
		WorkRef:          e.WorkRef,
		WorkTitle:        e.WorkTitle,
		MatchedTags:      matched,
		AuthorAccountID:  e.AuthorAccountID,
		AuthorUID:        e.AuthorUID,
		EnrollmentSource: e.EnrollmentSource,
		PopularityScore:  e.PopularityScore,
		JudgeScore:       e.JudgeScore,
		FinalScore:       e.FinalScore,
		Rank:             e.Rank,
		RewardStatus:     e.RewardStatus,
		SubmittedAt:      e.SubmittedAt,
		UpdatedAt:        e.UpdatedAt,
	}
}

func toContestRewardData(r api.ContestRewardRecord) ContestRewardData {
	return ContestRewardData{
		ID:           r.ID,
		ContestID:    r.ContestID,
		EntryID:      r.EntryID,
		AccountID:    r.AccountID,
		UID:          r.UID,
		Rank:         r.Rank,
		TierTitle:    r.TierTitle,
		Coins:        r.Coins,
		BadgeCode:    r.BadgeCode,
		CoinTxID:     r.CoinTxID,
		CoinEntryID:  r.CoinEntryID,
		CreditStatus: r.CreditStatus,
		IssuedAt:     r.IssuedAt,
		IssuedBy:     r.IssuedBy,
	}
}

// --- 3A. Editorial CMS DTOs ---

type EditorialDocData struct {
	ID           string `json:"id"`
	DocType      string `json:"docType"`
	Slug         string `json:"slug,omitempty"`
	Category     string `json:"category,omitempty"`
	VersionTag   string `json:"versionTag,omitempty"`
	Title        string `json:"title"`
	Summary      string `json:"summary,omitempty"`
	BodyMarkdown string `json:"bodyMarkdown"`
	Pinned       bool   `json:"pinned"`
	Published    bool   `json:"published"`
	PublishedAt  int64  `json:"publishedAt"`
	Locale       string `json:"locale"`
	UpdatedAt    int64  `json:"updatedAt"`
	UpdatedBy    string `json:"updatedBy,omitempty"`
}

type CreateEditorialDocRequest struct {
	DocType      string `json:"docType"`
	Slug         string `json:"slug"`
	Category     string `json:"category"`
	VersionTag   string `json:"versionTag"`
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	BodyMarkdown string `json:"bodyMarkdown"`
	Pinned       bool   `json:"pinned"`
	Published    bool   `json:"published"`
	PublishedAt  int64  `json:"publishedAt"`
	Locale       string `json:"locale"`
}

type UpdateEditorialDocRequest struct {
	DocType      *string `json:"docType"`
	Slug         *string `json:"slug"`
	Category     *string `json:"category"`
	VersionTag   *string `json:"versionTag"`
	Title        *string `json:"title"`
	Summary      *string `json:"summary"`
	BodyMarkdown *string `json:"bodyMarkdown"`
	Pinned       *bool   `json:"pinned"`
	Published    *bool   `json:"published"`
	PublishedAt  *int64  `json:"publishedAt"`
	Locale       *string `json:"locale"`
}

func toEditorialDocData(d api.EditorialDoc, includeAdminMeta bool) EditorialDocData {
	out := EditorialDocData{
		ID:           d.ID,
		DocType:      d.DocType,
		Slug:         d.Slug,
		Category:     d.Category,
		VersionTag:   d.VersionTag,
		Title:        d.Title,
		Summary:      d.Summary,
		BodyMarkdown: d.BodyMarkdown,
		Pinned:       d.Pinned,
		Published:    d.Published,
		PublishedAt:  d.PublishedAt,
		Locale:       d.Locale,
		UpdatedAt:    d.UpdatedAt,
	}
	if includeAdminMeta {
		out.UpdatedBy = d.UpdatedBy
	}
	return out
}

// --- 3B. Support Ticket DTOs ---

type SupportTicketData struct {
	ID           string `json:"id"`
	AccountID    string `json:"accountId,omitempty"`
	UID          int64  `json:"uid,omitempty"`
	Category     string `json:"category"`
	Subject      string `json:"subject"`
	Status       string `json:"status"`
	Priority     string `json:"priority"`
	Assignee     string `json:"assignee,omitempty"`
	MessageCount int    `json:"messageCount"`
	LastReplyAt  int64  `json:"lastReplyAt"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
	ClosedAt     int64  `json:"closedAt,omitempty"`
}

type SupportTicketMessageData struct {
	ID              string `json:"id"`
	TicketID        string `json:"ticketId"`
	AuthorAccountID string `json:"authorAccountId,omitempty"`
	AuthorUID       int64  `json:"authorUid,omitempty"`
	AuthorRole      string `json:"authorRole"`
	Body            string `json:"body"`
	InternalNote    bool   `json:"internalNote,omitempty"`
	CreatedAt       int64  `json:"createdAt"`
}

type SupportTicketDetailData struct {
	Ticket   SupportTicketData          `json:"ticket"`
	Messages []SupportTicketMessageData `json:"messages"`
}

type CreateSupportTicketRequest struct {
	Category string `json:"category"`
	Subject  string `json:"subject"`
	Priority string `json:"priority"`
	Body     string `json:"body"`
}

type UserTicketReplyRequest struct {
	Body string `json:"body"`
}

type AdminUpdateTicketRequest struct {
	Assignee *string `json:"assignee"`
	Status   *string `json:"status"`
	Priority *string `json:"priority"`
}

type AdminTicketReplyRequest struct {
	Body         string  `json:"body"`
	InternalNote bool    `json:"internalNote"`
	Status       *string `json:"status"`
}

func toSupportTicketData(t api.SupportTicket, includeAdminMeta bool) SupportTicketData {
	d := SupportTicketData{
		ID:           t.ID,
		Category:     t.Category,
		Subject:      t.Subject,
		Status:       t.Status,
		Priority:     t.Priority,
		MessageCount: t.MessageCount,
		LastReplyAt:  t.LastReplyAt,
		CreatedAt:    t.CreatedAt,
		UpdatedAt:    t.UpdatedAt,
		ClosedAt:     t.ClosedAt,
	}
	if includeAdminMeta {
		d.AccountID = t.AccountID
		d.UID = t.UID
		d.Assignee = t.Assignee
	}
	return d
}

func toSupportTicketMessagesData(msgs []api.SupportTicketMessage, includeInternal bool) []SupportTicketMessageData {
	out := make([]SupportTicketMessageData, 0, len(msgs))
	for _, m := range msgs {
		// Defensive guard: never serialize internal notes on user-facing responses.
		if !includeInternal && m.InternalNote {
			continue
		}
		item := SupportTicketMessageData{
			ID:         m.ID,
			TicketID:   m.TicketID,
			AuthorRole: m.AuthorRole,
			Body:       m.Body,
			CreatedAt:  m.CreatedAt,
		}
		if includeInternal {
			item.AuthorAccountID = m.AuthorAccountID
			item.AuthorUID = m.AuthorUID
			item.InternalNote = m.InternalNote
		}
		out = append(out, item)
	}
	return out
}

// --- 4. Status Page DTOs ---

type HealthSampleData struct {
	ID        string `json:"id,omitempty"`
	Component string `json:"component"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message,omitempty"`
	SampledAt int64  `json:"sampledAt"`
}

type ComponentStatusData struct {
	Component        string             `json:"component"`
	Status           string             `json:"status"`
	Uptime24hPercent float64            `json:"uptime24hPercent"`
	AvgLatencyMs     float64            `json:"avgLatencyMs"`
	LatestLatencyMs  int64              `json:"latestLatencyMs"`
	LatestSampledAt  int64              `json:"latestSampledAt"`
	TotalSamples     int                `json:"totalSamples"`
	DegradedCount    int                `json:"degradedCount"`
	OutageCount      int                `json:"outageCount"`
	RecentSamples    []HealthSampleData `json:"recentSamples"`
}

type IncidentUpdateData struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	CreatedAt int64  `json:"createdAt"`
	Author    string `json:"author,omitempty"`
}

type StatusIncidentData struct {
	ID                 string               `json:"id"`
	Title              string               `json:"title"`
	Severity           string               `json:"severity"`
	Status             string               `json:"status"`
	AffectedComponents []string             `json:"affectedComponents"`
	Updates            []IncidentUpdateData `json:"updates"`
	StartedAt          int64                `json:"startedAt"`
	ResolvedAt         int64                `json:"resolvedAt,omitempty"`
	UpdatedAt          int64                `json:"updatedAt"`
}

type StatusSummaryData struct {
	OverallStatus   string                `json:"overallStatus"`
	UpdatedAt       int64                 `json:"updatedAt"`
	Components      []ComponentStatusData `json:"components"`
	ActiveIncidents []StatusIncidentData  `json:"activeIncidents"`
}

type CreateIncidentRequest struct {
	Title              string   `json:"title"`
	Severity           string   `json:"severity"`
	Status             string   `json:"status"`
	AffectedComponents []string `json:"affectedComponents"`
	Message            string   `json:"message"`
	StartedAt          int64    `json:"startedAt"`
}

type AddIncidentUpdateRequest struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type UpdateIncidentRequest struct {
	Title              *string  `json:"title"`
	Severity           *string  `json:"severity"`
	Status             *string  `json:"status"`
	AffectedComponents []string `json:"affectedComponents"`
}

func toHealthSampleData(s api.HealthSample) HealthSampleData {
	return HealthSampleData{
		ID:        s.ID,
		Component: s.Component,
		Status:    s.Status,
		LatencyMs: s.LatencyMs,
		Message:   s.ProbeCode,
		SampledAt: s.SampledAt,
	}
}

func toComponentStatusData(c domain.ComponentSummary) ComponentStatusData {
	recent := make([]HealthSampleData, 0, len(c.RecentSamples))
	for _, s := range c.RecentSamples {
		recent = append(recent, toHealthSampleData(s))
	}
	return ComponentStatusData{
		Component:        c.Component,
		Status:           c.Status,
		Uptime24hPercent: c.Uptime24hPercent,
		AvgLatencyMs:     c.AvgLatencyMs,
		LatestLatencyMs:  c.LatestLatencyMs,
		LatestSampledAt:  c.LatestSampledAt,
		TotalSamples:     c.TotalSamples,
		DegradedCount:    c.DegradedCount,
		OutageCount:      c.OutageCount,
		RecentSamples:    recent,
	}
}

func toStatusIncidentData(inc api.StatusIncident) StatusIncidentData {
	comps := inc.AffectedComponents
	if comps == nil {
		comps = []string{}
	}
	updates := make([]IncidentUpdateData, 0, len(inc.Updates))
	for _, u := range inc.Updates {
		updates = append(updates, IncidentUpdateData{
			ID:        u.ID,
			Status:    u.Status,
			Message:   u.Message,
			CreatedAt: u.CreatedAt,
			Author:    u.Author,
		})
	}
	return StatusIncidentData{
		ID:                 inc.ID,
		Title:              inc.Title,
		Severity:           inc.Severity,
		Status:             inc.Status,
		AffectedComponents: comps,
		Updates:            updates,
		StartedAt:          inc.StartedAt,
		ResolvedAt:         inc.ResolvedAt,
		UpdatedAt:          inc.UpdatedAt,
	}
}

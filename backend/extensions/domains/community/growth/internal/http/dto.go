package httpapi

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

// --- Item 1: EXP & Leveling DTOs ---

type GrowthAccountData struct {
	AccountID          string           `json:"accountId"`
	UID                int64            `json:"uid"`
	TotalExp           int64            `json:"totalExp"`
	Level              int              `json:"level"`
	NextLevelExp       int64            `json:"nextLevelExp"`
	ExpToNextLevel     int64            `json:"expToNextLevel"`
	IsFormalMember     bool             `json:"isFormalMember"`
	UnlockedPartitions []string         `json:"unlockedPartitions"`
	RetroactiveCards   int64            `json:"retroactiveCards"`
	CurrentStreak      int              `json:"currentStreak"`
	LongestStreak      int              `json:"longestStreak"`
	LastCheckinDay     string           `json:"lastCheckinDay,omitempty"`
	DailyEarnedToday   map[string]int64 `json:"dailyEarnedToday"`
	DailyCaps          map[string]int64 `json:"dailyCaps"`
	UpdatedAt          int64            `json:"updatedAt"`
}

type ExpLedgerEntryData struct {
	EventID      string `json:"eventId"`
	Action       string `json:"action"`
	Amount       int64  `json:"amount"`
	DayKey       string `json:"dayKey"`
	RefID        string `json:"refId,omitempty"`
	BalanceAfter int64  `json:"balanceAfter"`
	LevelAfter   int    `json:"levelAfter"`
	Reason       string `json:"reason,omitempty"`
	CreatedAt    int64  `json:"createdAt"`
}

type EquippedMedalData struct {
	CreatorAccountID string `json:"creatorAccountId"`
	CreatorUID       int64  `json:"creatorUid"`
	MedalName        string `json:"medalName"`
	Level            int    `json:"level"`
	Intimacy         int64  `json:"intimacy"`
	Active           bool   `json:"active"`
}

type PublicLevelData struct {
	UID                int64              `json:"uid"`
	Level              int                `json:"level"`
	TotalExp           int64              `json:"totalExp"`
	IsFormalMember     bool               `json:"isFormalMember"`
	UnlockedPartitions []string           `json:"unlockedPartitions"`
	EquippedMedal      *EquippedMedalData `json:"equippedMedal,omitempty"`
}

type AdminAdjustExpRequest struct {
	Delta  int64  `json:"delta"`
	Reason string `json:"reason"`
}

type AdminAdjustExpData struct {
	AccountID     string `json:"accountId"`
	UID           int64  `json:"uid"`
	Delta         int64  `json:"delta"`
	TotalExp      int64  `json:"totalExp"`
	PreviousLevel int    `json:"previousLevel"`
	Level         int    `json:"level"`
	EventID       string `json:"eventId"`
	Reason        string `json:"reason,omitempty"`
	AdjustedAt    int64  `json:"adjustedAt"`
}

// --- Item 2: Quiz Engine DTOs ---

type CreateQuizSessionRequest struct {
	Category string `json:"category"`
}

type PublicQuizQuestionData struct {
	QuestionID string   `json:"questionId"`
	Prompt     string   `json:"prompt"`
	Options    []string `json:"options"`
	Difficulty string   `json:"difficulty"`
}

type QuizSessionData struct {
	SessionID    string                   `json:"sessionId"`
	Category     string                   `json:"category"`
	Questions    []PublicQuizQuestionData `json:"questions,omitempty"`
	StartedAt    int64                    `json:"startedAt"`
	ExpiresAt    int64                    `json:"expiresAt"`
	SubmittedAt  int64                    `json:"submittedAt,omitempty"`
	Score        int                      `json:"score"`
	CorrectCount int                      `json:"correctCount"`
	TotalCount   int                      `json:"totalCount"`
	PassScore    int                      `json:"passScore"`
	Passed       bool                     `json:"passed"`
	Status       string                   `json:"status"`
}

type QuizAnswerRequest struct {
	QuestionID    string `json:"questionId"`
	SelectedIndex int    `json:"selectedIndex"`
}

type SubmitQuizRequest struct {
	Answers []QuizAnswerRequest `json:"answers"`
}

type SubmitQuizData struct {
	Session           QuizSessionData `json:"session"`
	PromotedFormal    bool            `json:"promotedFormal"`
	UnlockedPartition string          `json:"unlockedPartition,omitempty"`
	ExpAwarded        int64           `json:"expAwarded"`
	TotalExp          int64           `json:"totalExp"`
	Level             int             `json:"level"`
}

type AdminQuizQuestionData struct {
	QuestionID   string   `json:"questionId"`
	Category     string   `json:"category"`
	Prompt       string   `json:"prompt"`
	Options      []string `json:"options"`
	CorrectIndex int      `json:"correctIndex"`
	Difficulty   string   `json:"difficulty"`
	Active       bool     `json:"active"`
	CreatedAt    int64    `json:"createdAt"`
	UpdatedAt    int64    `json:"updatedAt"`
}

type CreateQuizQuestionRequest struct {
	Category     string   `json:"category"`
	Prompt       string   `json:"prompt"`
	Options      []string `json:"options"`
	CorrectIndex int      `json:"correctIndex"`
	Difficulty   string   `json:"difficulty"`
	Active       *bool    `json:"active,omitempty"`
}

type UpdateQuizQuestionRequest struct {
	Category     *string  `json:"category,omitempty"`
	Prompt       *string  `json:"prompt,omitempty"`
	Options      []string `json:"options,omitempty"`
	CorrectIndex *int     `json:"correctIndex,omitempty"`
	Difficulty   *string  `json:"difficulty,omitempty"`
	Active       *bool    `json:"active,omitempty"`
}

// --- Item 3: Check-In, Streak, Retroactive & Tasks DTOs ---

type CheckinData struct {
	DayKey           string `json:"dayKey"`
	AlreadyCheckedIn bool   `json:"alreadyCheckedIn"`
	CurrentStreak    int    `json:"currentStreak"`
	LongestStreak    int    `json:"longestStreak"`
	ExpAwarded       int64  `json:"expAwarded"`
	MilestoneExp     int64  `json:"milestoneExp"`
	CoinsAwarded     int64  `json:"coinsAwarded"`
	MilestoneCoins   int64  `json:"milestoneCoins"`
	TotalExp         int64  `json:"totalExp"`
	Level            int    `json:"level"`
	CoinBalance      int64  `json:"coinBalance"`
}

type RetroactiveCheckinRequest struct {
	DayKey        string `json:"dayKey"`
	PaymentMethod string `json:"paymentMethod,omitempty"`
}

type RetroactiveCheckinData struct {
	DayKey           string `json:"dayKey"`
	PaidWith         string `json:"paidWith"`
	CoinsSpent       int64  `json:"coinsSpent"`
	RetroactiveCards int64  `json:"retroactiveCards"`
	CurrentStreak    int    `json:"currentStreak"`
	LongestStreak    int    `json:"longestStreak"`
	ExpAwarded       int64  `json:"expAwarded"`
	TotalExp         int64  `json:"totalExp"`
	Level            int    `json:"level"`
	CoinBalance      int64  `json:"coinBalance"`
}

type CheckinCalendarRecordData struct {
	DayKey       string `json:"dayKey"`
	Retroactive  bool   `json:"retroactive"`
	StreakAfter  int    `json:"streakAfter"`
	ExpAwarded   int64  `json:"expAwarded"`
	CoinsAwarded int64  `json:"coinsAwarded"`
	CreatedAt    int64  `json:"createdAt"`
}

type CheckinCalendarData struct {
	Month            string                      `json:"month"`
	Records          []CheckinCalendarRecordData `json:"records"`
	CurrentStreak    int                         `json:"currentStreak"`
	LongestStreak    int                         `json:"longestStreak"`
	RetroactiveCards int64                       `json:"retroactiveCards"`
	CheckedInToday   bool                        `json:"checkedInToday"`
}

type TaskDefData struct {
	TaskID      string `json:"taskId"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	ActionKey   string `json:"actionKey"`
	TargetCount int64  `json:"targetCount"`
	ExpReward   int64  `json:"expReward"`
	CoinReward  int64  `json:"coinReward"`
	Active      bool   `json:"active"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type TaskProgressData struct {
	Task        TaskDefData `json:"task"`
	PeriodKey   string      `json:"periodKey"`
	Progress    int64       `json:"progress"`
	Completed   bool        `json:"completed"`
	CompletedAt int64       `json:"completedAt,omitempty"`
	Claimed     bool        `json:"claimed"`
	ClaimedAt   int64       `json:"claimedAt,omitempty"`
}

type RecordTaskProgressRequest struct {
	ActionKey string `json:"actionKey,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	Delta     int64  `json:"delta,omitempty"`
}

type ClaimTaskData struct {
	TaskID       string `json:"taskId"`
	PeriodKey    string `json:"periodKey"`
	ExpAwarded   int64  `json:"expAwarded"`
	CoinsAwarded int64  `json:"coinsAwarded"`
	TotalExp     int64  `json:"totalExp"`
	Level        int    `json:"level"`
	CoinBalance  int64  `json:"coinBalance"`
}

type CreateTaskDefRequest struct {
	TaskID      string `json:"taskId,omitempty"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	ActionKey   string `json:"actionKey"`
	TargetCount int64  `json:"targetCount"`
	ExpReward   int64  `json:"expReward"`
	CoinReward  int64  `json:"coinReward"`
	Active      *bool  `json:"active,omitempty"`
}

type UpdateTaskDefRequest struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	ActionKey   *string `json:"actionKey,omitempty"`
	TargetCount *int64  `json:"targetCount,omitempty"`
	ExpReward   *int64  `json:"expReward,omitempty"`
	CoinReward  *int64  `json:"coinReward,omitempty"`
	Active      *bool   `json:"active,omitempty"`
}

// --- Item 4: Unified Double-Entry Coin Ledger DTOs ---

type CoinBalanceData struct {
	AccountID     string `json:"accountId"`
	Balance       int64  `json:"balance"`
	TotalCredited int64  `json:"totalCredited"`
	TotalDebited  int64  `json:"totalDebited"`
	Version       int64  `json:"version"`
	UpdatedAt     int64  `json:"updatedAt"`
}

type CoinJournalEntryData struct {
	EntryID        string `json:"entryId"`
	TxID           string `json:"txId"`
	DebitAccount   string `json:"debitAccount"`
	CreditAccount  string `json:"creditAccount"`
	Direction      string `json:"direction"`
	Amount         int64  `json:"amount"`
	Reason         string `json:"reason"`
	RefKind        string `json:"refKind,omitempty"`
	RefID          string `json:"refId,omitempty"`
	BalanceAfter   int64  `json:"balanceAfter"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	CreatedAt      int64  `json:"createdAt"`
}

type CoinLedgerPageData struct {
	Wallet  CoinBalanceData        `json:"wallet"`
	Entries []CoinJournalEntryData `json:"entries"`
}

type SpendCoinsRequest struct {
	Reason         string `json:"reason"`
	Amount         int64  `json:"amount,omitempty"`
	RefKind        string `json:"refKind,omitempty"`
	RefID          string `json:"refId,omitempty"`
	IdempotencyKey string `json:"idempotencyKey"`
}

type SpendCoinsData struct {
	EntryID          string `json:"entryId"`
	TxID             string `json:"txId"`
	Amount           int64  `json:"amount"`
	Reason           string `json:"reason"`
	BalanceAfter     int64  `json:"balanceAfter"`
	Idempotent       bool   `json:"idempotent"`
	RetroactiveCards int64  `json:"retroactiveCards"`
}

// --- Item 5: Creator Fanclub & Fan Medals DTOs ---

type CreateFanclubRequest struct {
	MedalName   string `json:"medalName"`
	Description string `json:"description,omitempty"`
}

type UpdateFanclubRequest struct {
	MedalName   *string `json:"medalName,omitempty"`
	Description *string `json:"description,omitempty"`
	Active      *bool   `json:"active,omitempty"`
}

type FanclubData struct {
	CreatorAccountID string `json:"creatorAccountId"`
	CreatorUID       int64  `json:"creatorUid"`
	MedalName        string `json:"medalName"`
	Description      string `json:"description,omitempty"`
	MemberCount      int64  `json:"memberCount"`
	Active           bool   `json:"active"`
	CreatedAt        int64  `json:"createdAt"`
	UpdatedAt        int64  `json:"updatedAt"`
}

type FanclubMemberData struct {
	CreatorAccountID string `json:"creatorAccountId"`
	CreatorUID       int64  `json:"creatorUid"`
	MedalName        string `json:"medalName"`
	Intimacy         int64  `json:"intimacy"`
	DailyIntimacy    int64  `json:"dailyIntimacy"`
	LastIntimacyDay  string `json:"lastIntimacyDay,omitempty"`
	Level            int    `json:"level"`
	Equipped         bool   `json:"equipped"`
	Active           bool   `json:"active"`
	JoinedAt         int64  `json:"joinedAt"`
}

type PublicFanclubData struct {
	Fanclub          FanclubData        `json:"fanclub"`
	ViewerMembership *FanclubMemberData `json:"viewerMembership,omitempty"`
}

type JoinFanclubData struct {
	Joined     bool              `json:"joined"`
	Membership FanclubMemberData `json:"membership"`
}

type RecordIntimacyRequest struct {
	Amount int64  `json:"amount"`
	Source string `json:"source,omitempty"`
}

type RecordIntimacyData struct {
	CreatorAccountID string `json:"creatorAccountId"`
	CreatorUID       int64  `json:"creatorUid"`
	MedalName        string `json:"medalName"`
	Intimacy         int64  `json:"intimacy"`
	Added            int64  `json:"added"`
	Decayed          int64  `json:"decayed"`
	DailyIntimacy    int64  `json:"dailyIntimacy"`
	DailyCap         int64  `json:"dailyCap"`
	DailyRemaining   int64  `json:"dailyRemaining"`
	Capped           bool   `json:"capped"`
	Level            int    `json:"level"`
	PreviousLevel    int    `json:"previousLevel"`
	LeveledUp        bool   `json:"leveledUp"`
}

// --- Item 6: Annual Community Footprint Report DTOs ---

type AnnualReportData struct {
	AccountID      string   `json:"accountId"`
	UID            int64    `json:"uid"`
	Year           int      `json:"year"`
	TotalExpEarned int64    `json:"totalExpEarned"`
	LevelReached   int      `json:"levelReached"`
	CheckinDays    int      `json:"checkinDays"`
	LongestStreak  int      `json:"longestStreak"`
	CoinsEarned    int64    `json:"coinsEarned"`
	CoinsSpent     int64    `json:"coinsSpent"`
	FanclubsJoined int      `json:"fanclubsJoined"`
	QuizzesPassed  int      `json:"quizzesPassed"`
	TopTags        []string `json:"topTags"`
	Highlights     []string `json:"highlights"`
	GeneratedAt    int64    `json:"generatedAt"`
}

type GenerateAnnualReportRequest struct {
	AccountID string `json:"accountId,omitempty"`
	UID       int64  `json:"uid,omitempty"`
}

type EnqueueAnnualReportData struct {
	JobID  string `json:"jobId"`
	Year   int    `json:"year"`
	Queue  string `json:"queue"`
	Status string `json:"status"`
}

// --- Mappers ---

func toGrowthAccountData(a api.GrowthAccount) GrowthAccountData {
	parts := slices.Clone(a.UnlockedPartitions)
	if parts == nil {
		parts = []string{}
	}
	daily := a.DailyEarnedToday
	if daily == nil {
		daily = map[string]int64{}
	}
	caps := a.DailyCaps
	if caps == nil {
		caps = map[string]int64{}
	}
	return GrowthAccountData{
		AccountID:          a.AccountID,
		UID:                a.UID,
		TotalExp:           a.TotalExp,
		Level:              a.Level,
		NextLevelExp:       a.NextLevelExp,
		ExpToNextLevel:     a.ExpToNextLevel,
		IsFormalMember:     a.IsFormalMember,
		UnlockedPartitions: parts,
		RetroactiveCards:   a.RetroactiveCards,
		CurrentStreak:      a.CurrentStreak,
		LongestStreak:      a.LongestStreak,
		LastCheckinDay:     a.LastCheckinDay,
		DailyEarnedToday:   daily,
		DailyCaps:          caps,
		UpdatedAt:          a.UpdatedAt,
	}
}

func toExpLedgerList(rows []api.ExpLedgerEntry) []ExpLedgerEntryData {
	out := make([]ExpLedgerEntryData, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExpLedgerEntryData{
			EventID:      r.EventID,
			Action:       r.Action,
			Amount:       r.Amount,
			DayKey:       r.DayKey,
			RefID:        r.RefID,
			BalanceAfter: r.BalanceAfter,
			LevelAfter:   r.LevelAfter,
			Reason:       r.Reason,
			CreatedAt:    r.CreatedAt,
		})
	}
	return out
}

func toQuizSessionData(s api.QuizSession, includeQuestions bool) QuizSessionData {
	var qs []PublicQuizQuestionData
	if includeQuestions && len(s.Questions) > 0 {
		qs = make([]PublicQuizQuestionData, 0, len(s.Questions))
		for _, q := range s.Questions {
			qs = append(qs, PublicQuizQuestionData{
				QuestionID: q.QuestionID,
				Prompt:     q.Prompt,
				Options:    slices.Clone(q.Options),
				Difficulty: q.Difficulty,
			})
		}
	}
	return QuizSessionData{
		SessionID:    s.SessionID,
		Category:     s.Category,
		Questions:    qs,
		StartedAt:    s.StartedAt,
		ExpiresAt:    s.ExpiresAt,
		SubmittedAt:  s.SubmittedAt,
		Score:        s.Score,
		CorrectCount: s.CorrectCount,
		TotalCount:   s.TotalCount,
		PassScore:    s.PassScore,
		Passed:       s.Passed,
		Status:       s.Status,
	}
}

func toAdminQuizQuestionData(q api.QuizQuestion) AdminQuizQuestionData {
	return AdminQuizQuestionData{
		QuestionID:   q.QuestionID,
		Category:     q.Category,
		Prompt:       q.Prompt,
		Options:      slices.Clone(q.Options),
		CorrectIndex: q.CorrectIndex,
		Difficulty:   q.Difficulty,
		Active:       q.Active,
		CreatedAt:    q.CreatedAt,
		UpdatedAt:    q.UpdatedAt,
	}
}

func toTaskDefData(t api.TaskDef) TaskDefData {
	return TaskDefData{
		TaskID:      t.TaskID,
		Kind:        t.Kind,
		Title:       t.Title,
		Description: t.Description,
		ActionKey:   t.ActionKey,
		TargetCount: t.TargetCount,
		ExpReward:   t.ExpReward,
		CoinReward:  t.CoinReward,
		Active:      t.Active,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}

func toTaskProgressList(rows []api.TaskProgressView) []TaskProgressData {
	out := make([]TaskProgressData, 0, len(rows))
	for _, r := range rows {
		out = append(out, TaskProgressData{
			Task:        toTaskDefData(r.Task),
			PeriodKey:   r.PeriodKey,
			Progress:    r.Progress,
			Completed:   r.Completed,
			CompletedAt: r.CompletedAt,
			Claimed:     r.Claimed,
			ClaimedAt:   r.ClaimedAt,
		})
	}
	return out
}

func toFanclubData(f api.Fanclub) FanclubData {
	return FanclubData{
		CreatorAccountID: f.CreatorAccountID,
		CreatorUID:       f.CreatorUID,
		MedalName:        f.MedalName,
		Description:      f.Description,
		MemberCount:      f.MemberCount,
		Active:           f.Active,
		CreatedAt:        f.CreatedAt,
		UpdatedAt:        f.UpdatedAt,
	}
}

func toFanclubMemberData(m api.FanclubMember) FanclubMemberData {
	return FanclubMemberData{
		CreatorAccountID: m.CreatorAccountID,
		CreatorUID:       m.CreatorUID,
		MedalName:        m.MedalName,
		Intimacy:         m.Intimacy,
		DailyIntimacy:    m.DailyIntimacy,
		LastIntimacyDay:  m.LastIntimacyDay,
		Level:            m.Level,
		Equipped:         m.Equipped,
		Active:           m.Active,
		JoinedAt:         m.JoinedAt,
	}
}

func toAnnualReportData(r api.AnnualReport) AnnualReportData {
	tags := slices.Clone(r.TopTags)
	if tags == nil {
		tags = []string{}
	}
	highlights := slices.Clone(r.Highlights)
	if highlights == nil {
		highlights = []string{}
	}
	return AnnualReportData{
		AccountID:      r.AccountID,
		UID:            r.UID,
		Year:           r.Year,
		TotalExpEarned: r.TotalExpEarned,
		LevelReached:   r.LevelReached,
		CheckinDays:    r.CheckinDays,
		LongestStreak:  r.LongestStreak,
		CoinsEarned:    r.CoinsEarned,
		CoinsSpent:     r.CoinsSpent,
		FanclubsJoined: r.FanclubsJoined,
		QuizzesPassed:  r.QuizzesPassed,
		TopTags:        tags,
		Highlights:     highlights,
		GeneratedAt:    r.GeneratedAt,
	}
}

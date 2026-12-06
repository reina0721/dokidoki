package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

type accountDoc struct {
	ID                 string   `bson:"_id"`
	AccountID          string   `bson:"accountId"`
	UID                int64    `bson:"uid"`
	TotalExp           int64    `bson:"totalExp"`
	Level              int      `bson:"level"`
	IsFormalMember     bool     `bson:"isFormalMember"`
	UnlockedPartitions []string `bson:"unlockedPartitions"`
	RetroactiveCards   int64    `bson:"retroactiveCards"`
	CurrentStreak      int      `bson:"currentStreak"`
	LongestStreak      int      `bson:"longestStreak"`
	LastCheckinDay     string   `bson:"lastCheckinDay"`
	UpdatedAt          int64    `bson:"updatedAt"`
}

type expLedgerDoc struct {
	EventID      string `bson:"eventId"`
	AccountID    string `bson:"accountId"`
	Action       string `bson:"action"`
	Amount       int64  `bson:"amount"`
	DayKey       string `bson:"dayKey"`
	RefID        string `bson:"refId,omitempty"`
	BalanceAfter int64  `bson:"balanceAfter"`
	LevelAfter   int    `bson:"levelAfter"`
	Reason       string `bson:"reason,omitempty"`
	CreatedAt    int64  `bson:"createdAt"`
}

type dailyExpDoc struct {
	AccountID string `bson:"accountId"`
	DayKey    string `bson:"dayKey"`
	Action    string `bson:"action"`
	Earned    int64  `bson:"earned"`
	UpdatedAt int64  `bson:"updatedAt"`
}

type quizQuestionDoc struct {
	QuestionID   string   `bson:"questionId"`
	Category     string   `bson:"category"`
	Prompt       string   `bson:"prompt"`
	Options      []string `bson:"options"`
	CorrectIndex int      `bson:"correctIndex"`
	Difficulty   string   `bson:"difficulty"`
	Active       bool     `bson:"active"`
	CreatedAt    int64    `bson:"createdAt"`
	UpdatedAt    int64    `bson:"updatedAt"`
}

type quizSessionDoc struct {
	SessionID    string   `bson:"sessionId"`
	AccountID    string   `bson:"accountId"`
	UID          int64    `bson:"uid"`
	Category     string   `bson:"category"`
	QuestionIDs  []string `bson:"questionIds"`
	StartedAt    int64    `bson:"startedAt"`
	ExpiresAt    int64    `bson:"expiresAt"`
	SubmittedAt  int64    `bson:"submittedAt,omitempty"`
	Score        int      `bson:"score"`
	CorrectCount int      `bson:"correctCount"`
	TotalCount   int      `bson:"totalCount"`
	PassScore    int      `bson:"passScore"`
	Passed       bool     `bson:"passed"`
	Status       string   `bson:"status"`
}

type checkinDoc struct {
	AccountID    string `bson:"accountId"`
	UID          int64  `bson:"uid"`
	DayKey       string `bson:"dayKey"`
	MonthKey     string `bson:"monthKey"`
	Retroactive  bool   `bson:"retroactive"`
	StreakAfter  int    `bson:"streakAfter"`
	ExpAwarded   int64  `bson:"expAwarded"`
	CoinsAwarded int64  `bson:"coinsAwarded"`
	CreatedAt    int64  `bson:"createdAt"`
}

type taskDefDoc struct {
	TaskID      string `bson:"taskId"`
	Kind        string `bson:"kind"`
	Title       string `bson:"title"`
	Description string `bson:"description,omitempty"`
	ActionKey   string `bson:"actionKey"`
	TargetCount int64  `bson:"targetCount"`
	ExpReward   int64  `bson:"expReward"`
	CoinReward  int64  `bson:"coinReward"`
	Active      bool   `bson:"active"`
	CreatedAt   int64  `bson:"createdAt"`
	UpdatedAt   int64  `bson:"updatedAt"`
}

type taskProgressDoc struct {
	AccountID   string `bson:"accountId"`
	TaskID      string `bson:"taskId"`
	PeriodKey   string `bson:"periodKey"`
	Progress    int64  `bson:"progress"`
	TargetCount int64  `bson:"targetCount"`
	Completed   bool   `bson:"completed"`
	CompletedAt int64  `bson:"completedAt,omitempty"`
	Claimed     bool   `bson:"claimed"`
	ClaimedAt   int64  `bson:"claimedAt,omitempty"`
	UpdatedAt   int64  `bson:"updatedAt"`
}

type coinAccountDoc struct {
	ID            string `bson:"_id"`
	AccountID     string `bson:"accountId"`
	Balance       int64  `bson:"balance"`
	TotalCredited int64  `bson:"totalCredited"`
	TotalDebited  int64  `bson:"totalDebited"`
	Version       int64  `bson:"version"`
	UpdatedAt     int64  `bson:"updatedAt"`
}

type coinJournalDoc struct {
	EntryID        string `bson:"entryId"`
	TxID           string `bson:"txId"`
	DebitAccount   string `bson:"debitAccount"`
	CreditAccount  string `bson:"creditAccount"`
	AccountID      string `bson:"accountId"`
	Direction      string `bson:"direction"`
	Amount         int64  `bson:"amount"`
	Reason         string `bson:"reason"`
	RefKind        string `bson:"refKind,omitempty"`
	RefID          string `bson:"refId,omitempty"`
	BalanceAfter   int64  `bson:"balanceAfter"`
	IdempotencyKey string `bson:"idempotencyKey,omitempty"`
	CreatedAt      int64  `bson:"createdAt"`
}

type fanclubDoc struct {
	ID               string `bson:"_id"`
	CreatorAccountID string `bson:"creatorAccountId"`
	CreatorUID       int64  `bson:"creatorUid"`
	MedalName        string `bson:"medalName"`
	Description      string `bson:"description,omitempty"`
	MemberCount      int64  `bson:"memberCount"`
	Active           bool   `bson:"active"`
	CreatedAt        int64  `bson:"createdAt"`
	UpdatedAt        int64  `bson:"updatedAt"`
}

type fanclubMemberDoc struct {
	CreatorAccountID string `bson:"creatorAccountId"`
	CreatorUID       int64  `bson:"creatorUid"`
	MemberAccountID  string `bson:"memberAccountId"`
	MemberUID        int64  `bson:"memberUid"`
	Intimacy         int64  `bson:"intimacy"`
	DailyIntimacy    int64  `bson:"dailyIntimacy"`
	LastIntimacyDay  string `bson:"lastIntimacyDay"`
	Level            int    `bson:"level"`
	Equipped         bool   `bson:"equipped"`
	JoinedAt         int64  `bson:"joinedAt"`
	UpdatedAt        int64  `bson:"updatedAt"`
}

type annualReportDoc struct {
	AccountID      string   `bson:"accountId"`
	UID            int64    `bson:"uid"`
	Year           int      `bson:"year"`
	TotalExpEarned int64    `bson:"totalExpEarned"`
	LevelReached   int      `bson:"levelReached"`
	CheckinDays    int      `bson:"checkinDays"`
	LongestStreak  int      `bson:"longestStreak"`
	CoinsEarned    int64    `bson:"coinsEarned"`
	CoinsSpent     int64    `bson:"coinsSpent"`
	FanclubsJoined int      `bson:"fanclubsJoined"`
	QuizzesPassed  int      `bson:"quizzesPassed"`
	TopTags        []string `bson:"topTags"`
	Highlights     []string `bson:"highlights"`
	GeneratedAt    int64    `bson:"generatedAt"`
}

func toExpLedgerEntry(d expLedgerDoc) api.ExpLedgerEntry {
	return api.ExpLedgerEntry{
		EventID:      d.EventID,
		AccountID:    d.AccountID,
		Action:       d.Action,
		Amount:       d.Amount,
		DayKey:       d.DayKey,
		RefID:        d.RefID,
		BalanceAfter: d.BalanceAfter,
		LevelAfter:   d.LevelAfter,
		Reason:       d.Reason,
		CreatedAt:    d.CreatedAt,
	}
}

func toQuizQuestion(d quizQuestionDoc) api.QuizQuestion {
	return api.QuizQuestion{
		QuestionID:   d.QuestionID,
		Category:     d.Category,
		Prompt:       d.Prompt,
		Options:      slices.Clone(d.Options),
		CorrectIndex: d.CorrectIndex,
		Difficulty:   d.Difficulty,
		Active:       d.Active,
		CreatedAt:    d.CreatedAt,
		UpdatedAt:    d.UpdatedAt,
	}
}

func toQuizSession(d quizSessionDoc) api.QuizSession {
	return api.QuizSession{
		SessionID:    d.SessionID,
		AccountID:    d.AccountID,
		UID:          d.UID,
		Category:     d.Category,
		QuestionIDs:  slices.Clone(d.QuestionIDs),
		StartedAt:    d.StartedAt,
		ExpiresAt:    d.ExpiresAt,
		SubmittedAt:  d.SubmittedAt,
		Score:        d.Score,
		CorrectCount: d.CorrectCount,
		TotalCount:   d.TotalCount,
		PassScore:    d.PassScore,
		Passed:       d.Passed,
		Status:       d.Status,
	}
}

func toCheckinRecord(d checkinDoc) api.CheckinRecord {
	return api.CheckinRecord{
		AccountID:    d.AccountID,
		UID:          d.UID,
		DayKey:       d.DayKey,
		MonthKey:     d.MonthKey,
		Retroactive:  d.Retroactive,
		StreakAfter:  d.StreakAfter,
		ExpAwarded:   d.ExpAwarded,
		CoinsAwarded: d.CoinsAwarded,
		CreatedAt:    d.CreatedAt,
	}
}

func toTaskDef(d taskDefDoc) api.TaskDef {
	return api.TaskDef{
		TaskID:      d.TaskID,
		Kind:        d.Kind,
		Title:       d.Title,
		Description: d.Description,
		ActionKey:   d.ActionKey,
		TargetCount: d.TargetCount,
		ExpReward:   d.ExpReward,
		CoinReward:  d.CoinReward,
		Active:      d.Active,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

func toCoinBalance(d coinAccountDoc) api.CoinBalance {
	return api.CoinBalance{
		AccountID:     d.AccountID,
		Balance:       d.Balance,
		TotalCredited: d.TotalCredited,
		TotalDebited:  d.TotalDebited,
		Version:       d.Version,
		UpdatedAt:     d.UpdatedAt,
	}
}

func toCoinJournalEntry(d coinJournalDoc) api.CoinJournalEntry {
	return api.CoinJournalEntry{
		EntryID:        d.EntryID,
		TxID:           d.TxID,
		DebitAccount:   d.DebitAccount,
		CreditAccount:  d.CreditAccount,
		AccountID:      d.AccountID,
		Direction:      d.Direction,
		Amount:         d.Amount,
		Reason:         d.Reason,
		RefKind:        d.RefKind,
		RefID:          d.RefID,
		BalanceAfter:   d.BalanceAfter,
		IdempotencyKey: d.IdempotencyKey,
		CreatedAt:      d.CreatedAt,
	}
}

func toFanclub(d fanclubDoc) api.Fanclub {
	return api.Fanclub{
		CreatorAccountID: d.CreatorAccountID,
		CreatorUID:       d.CreatorUID,
		MedalName:        d.MedalName,
		Description:      d.Description,
		MemberCount:      d.MemberCount,
		Active:           d.Active,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

func toAnnualReport(d annualReportDoc) api.AnnualReport {
	tags := slices.Clone(d.TopTags)
	if tags == nil {
		tags = []string{}
	}
	highlights := slices.Clone(d.Highlights)
	if highlights == nil {
		highlights = []string{}
	}
	return api.AnnualReport{
		AccountID:      d.AccountID,
		UID:            d.UID,
		Year:           d.Year,
		TotalExpEarned: d.TotalExpEarned,
		LevelReached:   d.LevelReached,
		CheckinDays:    d.CheckinDays,
		LongestStreak:  d.LongestStreak,
		CoinsEarned:    d.CoinsEarned,
		CoinsSpent:     d.CoinsSpent,
		FanclubsJoined: d.FanclubsJoined,
		QuizzesPassed:  d.QuizzesPassed,
		TopTags:        tags,
		Highlights:     highlights,
		GeneratedAt:    d.GeneratedAt,
	}
}

package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

type accountDoc struct {
	ID                 string   `store:"_id"`
	AccountID          string   `store:"accountId"`
	UID                int64    `store:"uid"`
	TotalExp           int64    `store:"totalExp"`
	Level              int      `store:"level"`
	IsFormalMember     bool     `store:"isFormalMember"`
	UnlockedPartitions []string `store:"unlockedPartitions"`
	RetroactiveCards   int64    `store:"retroactiveCards"`
	CurrentStreak      int      `store:"currentStreak"`
	LongestStreak      int      `store:"longestStreak"`
	LastCheckinDay     string   `store:"lastCheckinDay"`
	UpdatedAt          int64    `store:"updatedAt"`
}

type expLedgerDoc struct {
	EventID      string `store:"eventId"`
	AccountID    string `store:"accountId"`
	Action       string `store:"action"`
	Amount       int64  `store:"amount"`
	DayKey       string `store:"dayKey"`
	RefID        string `store:"refId,omitempty"`
	BalanceAfter int64  `store:"balanceAfter"`
	LevelAfter   int    `store:"levelAfter"`
	Reason       string `store:"reason,omitempty"`
	CreatedAt    int64  `store:"createdAt"`
}

type dailyExpDoc struct {
	AccountID string `store:"accountId"`
	DayKey    string `store:"dayKey"`
	Action    string `store:"action"`
	Earned    int64  `store:"earned"`
	UpdatedAt int64  `store:"updatedAt"`
}

type quizQuestionDoc struct {
	QuestionID   string   `store:"questionId"`
	Category     string   `store:"category"`
	Prompt       string   `store:"prompt"`
	Options      []string `store:"options"`
	CorrectIndex int      `store:"correctIndex"`
	Difficulty   string   `store:"difficulty"`
	Active       bool     `store:"active"`
	CreatedAt    int64    `store:"createdAt"`
	UpdatedAt    int64    `store:"updatedAt"`
}

type quizSessionDoc struct {
	SessionID    string   `store:"sessionId"`
	AccountID    string   `store:"accountId"`
	UID          int64    `store:"uid"`
	Category     string   `store:"category"`
	QuestionIDs  []string `store:"questionIds"`
	StartedAt    int64    `store:"startedAt"`
	ExpiresAt    int64    `store:"expiresAt"`
	SubmittedAt  int64    `store:"submittedAt,omitempty"`
	Score        int      `store:"score"`
	CorrectCount int      `store:"correctCount"`
	TotalCount   int      `store:"totalCount"`
	PassScore    int      `store:"passScore"`
	Passed       bool     `store:"passed"`
	Status       string   `store:"status"`
}

type checkinDoc struct {
	AccountID    string `store:"accountId"`
	UID          int64  `store:"uid"`
	DayKey       string `store:"dayKey"`
	MonthKey     string `store:"monthKey"`
	Retroactive  bool   `store:"retroactive"`
	StreakAfter  int    `store:"streakAfter"`
	ExpAwarded   int64  `store:"expAwarded"`
	CoinsAwarded int64  `store:"coinsAwarded"`
	CreatedAt    int64  `store:"createdAt"`
}

type taskDefDoc struct {
	TaskID      string `store:"taskId"`
	Kind        string `store:"kind"`
	Title       string `store:"title"`
	Description string `store:"description,omitempty"`
	ActionKey   string `store:"actionKey"`
	TargetCount int64  `store:"targetCount"`
	ExpReward   int64  `store:"expReward"`
	CoinReward  int64  `store:"coinReward"`
	Active      bool   `store:"active"`
	CreatedAt   int64  `store:"createdAt"`
	UpdatedAt   int64  `store:"updatedAt"`
}

type taskProgressDoc struct {
	AccountID   string `store:"accountId"`
	TaskID      string `store:"taskId"`
	PeriodKey   string `store:"periodKey"`
	Progress    int64  `store:"progress"`
	TargetCount int64  `store:"targetCount"`
	Completed   bool   `store:"completed"`
	CompletedAt int64  `store:"completedAt,omitempty"`
	Claimed     bool   `store:"claimed"`
	ClaimedAt   int64  `store:"claimedAt,omitempty"`
	UpdatedAt   int64  `store:"updatedAt"`
}

type coinAccountDoc struct {
	ID            string `store:"_id"`
	AccountID     string `store:"accountId"`
	Balance       int64  `store:"balance"`
	TotalCredited int64  `store:"totalCredited"`
	TotalDebited  int64  `store:"totalDebited"`
	Version       int64  `store:"version"`
	UpdatedAt     int64  `store:"updatedAt"`
}

type coinJournalDoc struct {
	EntryID        string `store:"entryId"`
	TxID           string `store:"txId"`
	DebitAccount   string `store:"debitAccount"`
	CreditAccount  string `store:"creditAccount"`
	AccountID      string `store:"accountId"`
	Direction      string `store:"direction"`
	Amount         int64  `store:"amount"`
	Reason         string `store:"reason"`
	RefKind        string `store:"refKind,omitempty"`
	RefID          string `store:"refId,omitempty"`
	BalanceAfter   int64  `store:"balanceAfter"`
	IdempotencyKey string `store:"idempotencyKey,omitempty"`
	CreatedAt      int64  `store:"createdAt"`
}

type escrowPayoutDoc struct {
	RecipientAccountID string `store:"recipientAccountId"`
	Amount             int64  `store:"amount"`
}

type coinEscrowDoc struct {
	ID                   string            `store:"_id"`
	EscrowID             string            `store:"escrowId"`
	PayerAccountID       string            `store:"payerAccountId"`
	Amount               int64             `store:"amount"`
	Reason               string            `store:"reason"`
	RefKind              string            `store:"refKind,omitempty"`
	RefID                string            `store:"refId,omitempty"`
	Status               string            `store:"status"`
	HoldIdempotencyKey   string            `store:"holdIdempotencyKey,omitempty"`
	SettleIdempotencyKey string            `store:"settleIdempotencyKey,omitempty"`
	Payouts              []escrowPayoutDoc `store:"payouts,omitempty"`
	CreatedAt            int64             `store:"createdAt"`
	SettledAt            int64             `store:"settledAt,omitempty"`
	UpdatedAt            int64             `store:"updatedAt"`
}

type fanclubDoc struct {
	ID               string `store:"_id"`
	CreatorAccountID string `store:"creatorAccountId"`
	CreatorUID       int64  `store:"creatorUid"`
	MedalName        string `store:"medalName"`
	Description      string `store:"description,omitempty"`
	MemberCount      int64  `store:"memberCount"`
	Active           bool   `store:"active"`
	CreatedAt        int64  `store:"createdAt"`
	UpdatedAt        int64  `store:"updatedAt"`
}

type fanclubMemberDoc struct {
	CreatorAccountID string `store:"creatorAccountId"`
	CreatorUID       int64  `store:"creatorUid"`
	MemberAccountID  string `store:"memberAccountId"`
	MemberUID        int64  `store:"memberUid"`
	Intimacy         int64  `store:"intimacy"`
	DailyIntimacy    int64  `store:"dailyIntimacy"`
	LastIntimacyDay  string `store:"lastIntimacyDay"`
	Level            int    `store:"level"`
	Equipped         bool   `store:"equipped"`
	JoinedAt         int64  `store:"joinedAt"`
	UpdatedAt        int64  `store:"updatedAt"`
}

type annualReportDoc struct {
	AccountID      string   `store:"accountId"`
	UID            int64    `store:"uid"`
	Year           int      `store:"year"`
	TotalExpEarned int64    `store:"totalExpEarned"`
	LevelReached   int      `store:"levelReached"`
	CheckinDays    int      `store:"checkinDays"`
	LongestStreak  int      `store:"longestStreak"`
	CoinsEarned    int64    `store:"coinsEarned"`
	CoinsSpent     int64    `store:"coinsSpent"`
	FanclubsJoined int      `store:"fanclubsJoined"`
	QuizzesPassed  int      `store:"quizzesPassed"`
	TopTags        []string `store:"topTags"`
	Highlights     []string `store:"highlights"`
	GeneratedAt    int64    `store:"generatedAt"`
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

func toEscrowRecord(d coinEscrowDoc, idempotent bool) api.EscrowRecord {
	payouts := make([]api.EscrowPayout, 0, len(d.Payouts))
	for _, p := range d.Payouts {
		payouts = append(payouts, api.EscrowPayout(p))
	}
	return api.EscrowRecord{
		Payouts:              payouts,
		SettleIdempotencyKey: d.SettleIdempotencyKey,
		EscrowID:             d.EscrowID,
		PayerAccountID:       d.PayerAccountID,
		Amount:               d.Amount,
		Reason:               d.Reason,
		RefKind:              d.RefKind,
		RefID:                d.RefID,
		Status:               d.Status,
		CreatedAt:            d.CreatedAt,
		SettledAt:            d.SettledAt,
		Idempotent:           idempotent,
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

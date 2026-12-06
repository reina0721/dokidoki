package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/locales"
)

const permGrowthManage = "admin.growth.manage"

// Guard structurally matches sessionguard.decisions@1.0.0.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// AccountSummary structurally matches accounts.directory@1.0.0.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.0.0.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// Handlers binds all 33 HTTP routes owned by domains.growth.
type Handlers struct {
	Store      api.Store
	Accounts   AccountDirectory
	RuntimeCfg runtimecfg.Reader
	Jobs       jobs.Enqueuer
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

// Register contributes all domains.growth HTTP routes to transport.http.routes@1.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// Item 1: EXP & LV0-LV6 Leveling
		{Method: http.MethodGet, Path: "/api/v1/me/growth", Handle: h.Guard.RequireSession(h.getMyGrowth)},
		{Method: http.MethodGet, Path: "/api/v1/me/growth/exp-ledger", Handle: h.Guard.RequireSession(h.listMyExpLedger)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/level", Handle: h.Guard.Optional(h.getUserLevel)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/exp/adjust", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminAdjustExp)},

		// Item 2: Membership & Partition Quiz Engine
		{Method: http.MethodPost, Path: "/api/v1/quizzes/sessions", Handle: h.Guard.RequireActiveSession(h.createQuizSession)},
		{Method: http.MethodPost, Path: "/api/v1/quizzes/sessions/{sessionId}/submit", Handle: h.Guard.RequireActiveSession(h.submitQuizSession)},
		{Method: http.MethodGet, Path: "/api/v1/me/quizzes/history", Handle: h.Guard.RequireSession(h.listMyQuizHistory)},
		{Method: http.MethodGet, Path: "/api/v1/admin/quizzes/questions", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminListQuizQuestions)},
		{Method: http.MethodPost, Path: "/api/v1/admin/quizzes/questions", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminCreateQuizQuestion)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/quizzes/questions/{questionId}", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminUpdateQuizQuestion)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/quizzes/questions/{questionId}", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminDeleteQuizQuestion)},

		// Item 3: Daily Check-In, Streak, Retroactive Make-Up & Task Center
		{Method: http.MethodPost, Path: "/api/v1/me/check-in", Handle: h.Guard.RequireActiveSession(h.checkIn)},
		{Method: http.MethodPost, Path: "/api/v1/me/check-in/retroactive", Handle: h.Guard.RequireActiveSession(h.retroactiveCheckIn)},
		{Method: http.MethodGet, Path: "/api/v1/me/check-in/calendar", Handle: h.Guard.RequireSession(h.getCheckinCalendar)},
		{Method: http.MethodGet, Path: "/api/v1/me/tasks", Handle: h.Guard.RequireSession(h.listMyTasks)},
		{Method: http.MethodPost, Path: "/api/v1/me/tasks/{taskId}/claim", Handle: h.Guard.RequireActiveSession(h.claimTask)},
		{Method: http.MethodPost, Path: "/api/v1/me/tasks/progress", Handle: h.Guard.RequireActiveSession(h.recordTaskProgress)},
		{Method: http.MethodGet, Path: "/api/v1/admin/tasks", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminListTasks)},
		{Method: http.MethodPost, Path: "/api/v1/admin/tasks", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminCreateTask)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/tasks/{taskId}", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminUpdateTask)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/tasks/{taskId}", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminDeleteTask)},

		// Item 4: Unified Double-Entry Virtual Coin Ledger
		{Method: http.MethodGet, Path: "/api/v1/me/coins/ledger", Handle: h.Guard.RequireSession(h.listMyCoinLedger)},
		{Method: http.MethodPost, Path: "/api/v1/me/coins/spend", Handle: h.Guard.RequireActiveSession(h.spendCoins)},

		// Item 5: Creator Fanclub & Site-Wide Fan Medals
		{Method: http.MethodPost, Path: "/api/v1/me/fanclub", Handle: h.Guard.RequireActiveSession(h.createMyFanclub)},
		{Method: http.MethodPatch, Path: "/api/v1/me/fanclub", Handle: h.Guard.RequireActiveSession(h.updateMyFanclub)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/fanclub", Handle: h.Guard.Optional(h.getUserFanclub)},
		{Method: http.MethodPost, Path: "/api/v1/fanclubs/{creatorUid}/join", Handle: h.Guard.RequireActiveSession(h.joinFanclub)},
		{Method: http.MethodDelete, Path: "/api/v1/fanclubs/{creatorUid}/join", Handle: h.Guard.RequireSession(h.leaveFanclub)},
		{Method: http.MethodPost, Path: "/api/v1/fanclubs/{creatorUid}/intimacy", Handle: h.Guard.RequireActiveSession(h.recordIntimacy)},
		{Method: http.MethodGet, Path: "/api/v1/me/fanclubs", Handle: h.Guard.RequireSession(h.listMyFanclubs)},
		{Method: http.MethodPut, Path: "/api/v1/me/fanclubs/{creatorUid}/equip", Handle: h.Guard.RequireActiveSession(h.equipFanMedal)},

		// Item 6: Personal Annual Community Footprint Report
		{Method: http.MethodGet, Path: "/api/v1/me/annual-reports/{year}", Handle: h.Guard.RequireSession(h.getMyAnnualReport)},
		{Method: http.MethodPost, Path: "/api/v1/admin/annual-reports/{year}/generate", Permission: permGrowthManage, Handle: h.Guard.RequirePermission(permGrowthManage, h.adminGenerateAnnualReport)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "growth"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "growth.rate_limited", nil)
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_input")
	case errors.Is(err, api.ErrInvalidExpAction):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_exp_action")
	case errors.Is(err, api.ErrInvalidQuizCategory):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_quiz_category")
	case errors.Is(err, api.ErrQuizBankEmpty):
		h.writeErr(w, r, http.StatusConflict, "growth.quiz_bank_empty")
	case errors.Is(err, api.ErrQuizQuestionNotFound):
		h.writeErr(w, r, http.StatusNotFound, "growth.quiz_question_not_found")
	case errors.Is(err, api.ErrQuizSessionNotFound):
		h.writeErr(w, r, http.StatusNotFound, "growth.quiz_session_not_found")
	case errors.Is(err, api.ErrQuizSessionExpired):
		h.writeErr(w, r, http.StatusConflict, "growth.quiz_session_expired")
	case errors.Is(err, api.ErrQuizAlreadySubmitted):
		h.writeErr(w, r, http.StatusConflict, "growth.quiz_already_submitted")
	case errors.Is(err, api.ErrInvalidRetroactiveDay):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_retroactive_day")
	case errors.Is(err, api.ErrAlreadyCheckedIn):
		h.writeErr(w, r, http.StatusConflict, "growth.already_checked_in")
	case errors.Is(err, api.ErrInsufficientRetroactiveCard):
		h.writeErr(w, r, http.StatusConflict, "growth.insufficient_retroactive_cards")
	case errors.Is(err, api.ErrTaskNotFound):
		h.writeErr(w, r, http.StatusNotFound, "growth.task_not_found")
	case errors.Is(err, api.ErrTaskNotCompleted):
		h.writeErr(w, r, http.StatusConflict, "growth.task_not_completed")
	case errors.Is(err, api.ErrTaskAlreadyClaimed):
		h.writeErr(w, r, http.StatusConflict, "growth.task_already_claimed")
	case errors.Is(err, api.ErrInvalidCoinReason):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_coin_reason")
	case errors.Is(err, api.ErrInvalidCoinAmount):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_coin_amount")
	case errors.Is(err, api.ErrInsufficientCoins):
		h.writeErr(w, r, http.StatusConflict, "growth.insufficient_coins")
	case errors.Is(err, api.ErrInvalidIdempotencyKey):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_idempotency_key")
	case errors.Is(err, api.ErrInvalidMedalName):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_medal_name")
	case errors.Is(err, api.ErrFanclubAlreadyExists):
		h.writeErr(w, r, http.StatusConflict, "growth.fanclub_already_exists")
	case errors.Is(err, api.ErrFanclubNotFound):
		h.writeErr(w, r, http.StatusNotFound, "growth.fanclub_not_found")
	case errors.Is(err, api.ErrFanclubInactive):
		h.writeErr(w, r, http.StatusConflict, "growth.fanclub_inactive")
	case errors.Is(err, api.ErrCannotJoinOwnFanclub):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.cannot_join_own_fanclub")
	case errors.Is(err, api.ErrNotFanclubMember):
		h.writeErr(w, r, http.StatusNotFound, "growth.not_fanclub_member")
	case errors.Is(err, api.ErrInvalidYear):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_year")
	case errors.Is(err, api.ErrUserNotFound):
		h.writeErr(w, r, http.StatusNotFound, "growth.user_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
	}
}

func (h Handlers) parseUID(w http.ResponseWriter, r *http.Request, param string) (int64, bool) {
	uid, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_uid")
		return 0, false
	}
	return uid, true
}

func (h Handlers) resolveAccountByUID(w http.ResponseWriter, r *http.Request, uid int64) (AccountSummary, bool) {
	if h.Accounts == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return AccountSummary{}, false
	}
	acct, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return AccountSummary{}, false
	}
	if !found || acct.AccountID == "" {
		h.writeErr(w, r, http.StatusNotFound, "growth.user_not_found")
		return AccountSummary{}, false
	}
	return acct, true
}

func (h Handlers) parseYear(w http.ResponseWriter, r *http.Request) (int, bool) {
	year, err := strconv.Atoi(r.PathValue("year"))
	if err != nil || year < api.MinAnnualReportYear || year > api.MaxAnnualReportYear {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_year")
		return 0, false
	}
	return year, true
}

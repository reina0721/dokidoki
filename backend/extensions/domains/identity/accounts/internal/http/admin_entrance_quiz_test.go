package http

import (
	"context"
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
)

type stubSecurityOps struct {
	adminQuestions []api.QuizQuestion
	adminErr       error
}

func (s stubSecurityOps) GetGovernancePolicy() api.GovernancePolicy { return api.GovernancePolicy{} }
func (s stubSecurityOps) GetRegistrationPolicy(context.Context) (api.RegistrationPolicy, error) {
	return api.RegistrationPolicy{}, nil
}
func (s stubSecurityOps) UpdateRegistrationPolicy(context.Context, access.Principal, string) (api.RegistrationPolicy, error) {
	return api.RegistrationPolicy{}, nil
}
func (s stubSecurityOps) GetEntranceQuiz(context.Context) ([]session.PublicQuizQuestion, error) {
	return nil, nil
}
func (s stubSecurityOps) GetAdminEntranceQuiz(context.Context) ([]api.QuizQuestion, error) {
	if s.adminErr != nil {
		return nil, s.adminErr
	}
	return s.adminQuestions, nil
}
func (s stubSecurityOps) SubmitEntranceQuiz(context.Context, map[string]int) (session.QuizSubmitResult, error) {
	return session.QuizSubmitResult{}, nil
}
func (s stubSecurityOps) UpdateEntranceQuiz(_ context.Context, _ access.Principal, qs []api.QuizQuestion) ([]api.QuizQuestion, error) {
	return qs, nil
}
func (s stubSecurityOps) LoginWithMagicLink(context.Context, signin.MagicLinkInput) signin.Result {
	return signin.Result{}
}
func (s stubSecurityOps) SetSessionTrusted(context.Context, access.Principal, string, bool) (bool, error) {
	return false, nil
}
func (s stubSecurityOps) RequestDeactivation(context.Context, access.Principal, string, int) session.DeactivationOutcome {
	return session.DeactivationOutcome{}
}
func (s stubSecurityOps) CancelDeactivation(context.Context, signin.CancelDeactivationInput) signin.Result {
	return signin.Result{}
}
func (s stubSecurityOps) Memorialize(context.Context, access.Principal, int64, string, string) (api.MemorialRecord, error) {
	return api.MemorialRecord{}, nil
}
func (s stubSecurityOps) Unmemorialize(context.Context, access.Principal, int64) (api.MemorialRecord, error) {
	return api.MemorialRecord{}, nil
}

func TestGetAdminEntranceQuizReturnsAnswersAndInactiveQuestions(t *testing.T) {
	routes := fakeRoutes{}
	p := access.Principal{AccountID: "0194a1b2-0000-7000-8000-000000000010", UID: 1, AuthMethod: access.AuthCookie}
	ops := stubSecurityOps{
		adminQuestions: []api.QuizQuestion{
			{QuestionID: "q1", Prompt: "Active Q", Options: []string{"A", "B"}, CorrectIndex: 1, Active: true},
			{QuestionID: "q2", Prompt: "Inactive Q", Options: []string{"X", "Y"}, CorrectIndex: 0, Active: false},
		},
	}
	if err := RegisterSecurity(routes, SecurityActions{Operations: ops}, fakeGuard{principal: &p}, &fakeCookies{}, stubResponder{}); err != nil {
		t.Fatalf("RegisterSecurity: %v", err)
	}
	h, ok := routes["GET /api/v1/admin/auth/entrance-quiz"]
	if !ok {
		t.Fatal("missing GET /api/v1/admin/auth/entrance-quiz route")
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/admin/auth/entrance-quiz", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != stdhttp.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control=no-store, got %q", got)
	}

	var env transport.Envelope[struct {
		Questions []EntranceQuizQuestionInput `json:"questions"`
	}]
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(env.Data.Questions) != 2 {
		t.Fatalf("expected 2 questions, got %d", len(env.Data.Questions))
	}
	if env.Data.Questions[0].CorrectIndex != 1 || !env.Data.Questions[0].Active {
		t.Fatalf("unexpected q1: %+v", env.Data.Questions[0])
	}
	if env.Data.Questions[1].CorrectIndex != 0 || env.Data.Questions[1].Active {
		t.Fatalf("unexpected q2 (expected inactive preserved): %+v", env.Data.Questions[1])
	}
}

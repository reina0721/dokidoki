package endpoint

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/read"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type secretIdentity struct {
	allowed       bool
	sessionChecks int
}

type consoleSecretFixture struct {
	status  error
	failure error
	values  map[string]json.RawMessage
}

func (s *consoleSecretFixture) Availability() error { return s.status }
func (s *consoleSecretFixture) Staging(context.Context) (map[string]json.RawMessage, error) {
	return s.values, s.failure
}

func TestSecretProviderPort(t *testing.T) {
	const disabled = "获取预生产环境后端环境变量机密失败，连接的后端并非生产或本地环境"
	for _, tc := range []struct {
		name   string
		port   StagingSecrets
		active bool
	}{
		{"absent", nil, false},
		{"typed nil AWS", (*read.Secrets)(nil), false},
		{"typed nil alternative", (*consoleSecretFixture)(nil), false},
		{"alternative", &consoleSecretFixture{values: map[string]json.RawMessage{"stage": json.RawMessage(`"local"`)}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			identity := &secretIdentity{allowed: true}
			router := Handler(tc.port, identity, wire{})
			req := httptest.NewRequest(http.MethodGet, "/secret/getStgEnvBackEndSecret", nil)
			req.AddCookie(&http.Cookie{Name: "uuid", Value: "console-user"})
			req.AddCookie(&http.Cookie{Name: "token", Value: "current"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			var result struct {
				Success bool
				Message string
				Result  json.RawMessage
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || result.Success != tc.active {
				t.Fatalf("unexpected envelope: %d %s", w.Code, w.Body.String())
			}
			if tc.active {
				if string(result.Result) != `{"envs":{"stage":"local"}}` || identity.sessionChecks != 1 {
					t.Fatalf("alternative provider: %s, session checks %d", result.Result, identity.sessionChecks)
				}
			} else if result.Message != disabled || string(result.Result) != "{}" || identity.sessionChecks != 0 {
				t.Fatalf("absent provider reached token check or changed result: %+v, checks %d", result, identity.sessionChecks)
			}
		})
	}
}

func (s *secretIdentity) AllowedPath(_ context.Context, subject Subject, path string) (bool, error) {
	return s.allowed && subject.UUID == "console-user" && path == "/secret/getStgEnvBackEndSecret", nil
}

func (s *secretIdentity) ValidSession(_ context.Context, subject Subject, token string) (bool, error) {
	s.sessionChecks++
	return subject.UUID == "console-user" && token == "current", nil
}

func TestSecretFailurePrecedence(t *testing.T) {
	const path = "/secret/getStgEnvBackEndSecret"
	tests := []struct {
		name, environment, region, token string
		allowed                          bool
		checks                           int
		message                          string
	}{
		{"path denied before availability", "stg", "", "stale", false, 0, ""},
		{"unavailable environment before token", "stg", "", "stale", true, 0, "获取预生产环境后端环境变量机密失败，连接的后端并非生产或本地环境"},
		{"missing client before token", "prod", "", "stale", true, 0, "获取预生产环境后端环境变量机密失败，未连接 AWS Secret Manage"},
		{"token before secret name", "dev", "us-east-1", "stale", true, 1, "获取预生产环境后端环境变量机密失败，用户 Token 校验未通过"},
		{"missing name after valid session", "dev", "us-east-1", "current", true, 1, "获取预生产环境后端环境变量机密失败，环境变量中未提供机密名"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := read.New(tc.environment, testReader(tc.region != ""))
			identity := &secretIdentity{allowed: tc.allowed}
			router := Handler(svc, identity, wire{})
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.AddCookie(&http.Cookie{Name: "uuid", Value: "console-user"})
			request.AddCookie(&http.Cookie{Name: "token", Value: tc.token})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if identity.sessionChecks != tc.checks {
				t.Fatalf("session checks: got %d, want %d", identity.sessionChecks, tc.checks)
			}
			if !tc.allowed {
				if response.Code != http.StatusForbidden {
					t.Fatalf("path denied with status %d", response.Code)
				}
				return
			}
			var envelope struct {
				Success bool
				Message string
				Result  json.RawMessage
			}
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || envelope.Success || envelope.Message != tc.message || string(envelope.Result) != "{}" || strings.Contains(response.Body.String(), tc.token) {
				t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestWriteEmptyStagingSecret(t *testing.T) {
	w := httptest.NewRecorder()
	writeSecret(wire{}, w, map[string]json.RawMessage{}, nil)
	var envelope struct {
		Success bool
		Result  json.RawMessage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.Success || string(envelope.Result) != `{"envs":{}}` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected empty secret response: %s", w.Body.String())
	}
}

type testReader bool

type readAudit func(context.Context, audit.Event) error

func (f readAudit) Record(ctx context.Context, e audit.Event) error { return f(ctx, e) }

type sequencedRead struct {
	consoleSecretFixture
	step func()
}

func (s sequencedRead) Staging(ctx context.Context) (map[string]json.RawMessage, error) {
	s.step()
	return s.consoleSecretFixture.Staging(ctx)
}

func TestSecretReadAuditFollowsBothAuthorizationAndRead(t *testing.T) {
	for _, tc := range []struct {
		name, token     string
		allowed         bool
		status, failure error
		want            []string
	}{
		{"path unavailable", "current", false, nil, nil, nil},
		{"environment before proof", "current", true, read.Environment, nil, nil},
		{"stale credential", "private-token", true, nil, nil, nil},
		{"authorized retrieval", "current", true, nil, nil, []string{"allowed", "fetch", "succeeded"}},
		{"provider failure", "current", true, nil, foreignFailure{}, []string{"allowed", "fetch", "failed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps []string
			svc := sequencedRead{consoleSecretFixture{status: tc.status, failure: tc.failure, values: map[string]json.RawMessage{"private-key": json.RawMessage(`"private-value"`)}}, func() { steps = append(steps, "fetch") }}
			id := operation.Info{CorrelationID: operation.NewCorrelationID()}
			rec := readAudit(func(ctx context.Context, e audit.Event) error {
				got, _ := operation.From(ctx)
				if got != id || e.Action != audit.Define("stagingsecrets.read") || e.Actor != audit.UUID("console-user") || e.Object.String() != "" {
					t.Fatal("untrusted actor, secret identifier or lost request context")
				}
				steps = append(steps, string(e.Outcome))
				return audit.ErrUnconfirmed
			})
			req := httptest.NewRequestWithContext(operation.With(t.Context(), id), "GET", "/secret/getStgEnvBackEndSecret", nil)
			req.Header.Set("Cookie", "uuid=console-user; token="+tc.token)
			w := httptest.NewRecorder()
			AuditedHandler(&svc, &secretIdentity{allowed: tc.allowed}, wire{}, rec).ServeHTTP(w, req)
			if !slices.Equal(steps, tc.want) || strings.Contains(w.Body.String(), "private-value") != (tc.name == "authorized retrieval") {
				t.Fatalf("unexpected read sequence %v or response projection", steps)
			}
		})
	}
}

func (r testReader) Configured() bool { return bool(r) }
func (testReader) ReadResource(context.Context, secrets.Resource) (secrets.Text, error) {
	return secrets.Text{State: secrets.Unbound}, nil
}

type wire struct{}

func (wire) Write(w http.ResponseWriter, v any) {
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}
func (s *secretIdentity) Protect(byUID bool, reject func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if byUID {
			panic("expected UUID")
		}
		uuid, _ := r.Cookie("uuid")
		actor := Subject{UUID: uuid.Value}
		if allowed, _ := s.AllowedPath(r.Context(), actor, r.URL.Path); !allowed {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		action, ok := prepare(w, r, actor)
		if !ok {
			return
		}
		token, _ := r.Cookie("token")
		if valid, _ := s.ValidSession(r.Context(), actor, token.Value); !valid {
			reject(w)
			return
		}
		action()
	}
}

type foreignFailure struct{}

func (foreignFailure) Error() string { panic("formatted a private error") }
func (foreignFailure) Is(error) bool { panic("private matcher") }
func (foreignFailure) As(any) bool   { panic("private matcher") }

func TestReplacementFailureNeverExposesErrorOrPartialValues(t *testing.T) {
	const path = "/secret/getStgEnvBackEndSecret"
	const safe = "获取预生产环境后端环境变量机密时出错，获取数据失败"
	for _, tc := range []struct {
		name            string
		status, failure error
		outcome         transport.Result
		checks          int
	}{
		{"availability", foreignFailure{}, nil, transport.DependencyFailure, 0},
		{"read", nil, foreignFailure{}, transport.DependencyFailure, 1},
		{"cancel", nil, context.Canceled, transport.Canceled, 1},
		{"timeout", nil, context.DeadlineExceeded, transport.TimedOut, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &consoleSecretFixture{status: tc.status, failure: tc.failure, values: map[string]json.RawMessage{"private-key": json.RawMessage(`"private-value"`)}}
			id := &secretIdentity{allowed: true}
			ctx := transport.BeginRequest(t.Context(), operation.Info{})
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: "uuid", Value: "console-user"})
			req.AddCookie(&http.Cookie{Name: "token", Value: "current"})
			w := httptest.NewRecorder()
			Handler(svc, id, wire{}).ServeHTTP(w, req)
			want := `{"success":false,"message":"` + safe + `","result":{}}`
			got, _ := transport.RequestResult(ctx)
			if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != want || w.Header().Get("Cache-Control") != "no-store" || got != tc.outcome || id.sessionChecks != tc.checks {
				t.Fatalf("status=%d result=%d checks=%d; safe owner response mismatch", w.Code, got, id.sessionChecks)
			}
		})
	}
}

package paperaccounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	verify "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Routes []transport.Route

func NewRoutes() *Routes                           { return new(Routes) }
func (*Routes) Identity(r transport.Route) string  { return r.ID }
func (r *Routes) AddRoute(x transport.Route) error { *r = append(*r, x); return nil }

type ExerciseInputs struct {
	Units  spi.UnitSink
	Proofs verify.Proofs
	Routes *Routes
}

func Exercise(in ExerciseInputs) error {
	return in.Units.Add(host.Unit{ID: "platform.paperaccounts.exercise", Start: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		mux := http.NewServeMux()
		for _, r := range *in.Routes {
			mux.Handle(r.Method+" "+r.Path, r.Handle)
		}
		srv := httptest.NewServer(mux)
		defer srv.Close()
		available := func(want bool) error {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/invitations/"+code+"/availability", nil)
			if err != nil {
				return err
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var body struct {
				Data struct {
					Code      string
					Available *bool
				}
			}
			if err = json.NewDecoder(resp.Body).Decode(&body); err != nil {
				return err
			}
			if resp.StatusCode != http.StatusOK || body.Data.Code != code || body.Data.Available == nil || *body.Data.Available != want {
				return fmt.Errorf("unexpected invitation availability response %d", resp.StatusCode)
			}
			return nil
		}
		if _, err := os.Stat("independent-store.json"); err == nil {
			saved, err := readState()
			if err != nil {
				return err
			}
			if !saved.Claimed || saved.UID != 2 || saved.Email != "accepted@example.test" || saved.SessionID != "paper-session" || saved.TokenHash == "" || saved.Name != "accepted" {
				return errors.New("restart lost committed registration")
			}
			if err = available(false); err != nil {
				return err
			}
			fmt.Println("restored")
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := available(true); err != nil {
			return err
		}
		if state := in.Proofs.StateByEmail(ctx, "owner@example.test"); state.Condition != verify.FactorEmailEnabled {
			return errors.New("independent factor lookup failed")
		}
		type registration struct {
			Data struct {
				AccountID            string
				UID                  int64
				SessionID, ExpiresAt string
			}
			Error struct{ Code, Message, RequestID string }
		}
		register := func(name string, wantStatus int) (registration, []*http.Cookie, error) {
			var body registration
			payload := fmt.Sprintf(`{"email":"%s@example.test","username":"%s","verificationCode":"123456","password":"fixture-secret","invitationCode":%q}`, name, name, code)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/v1/auth/register", strings.NewReader(payload))
			if err != nil {
				return body, nil, err
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := srv.Client().Do(req)
			if err != nil {
				return body, nil, err
			}
			defer resp.Body.Close()
			dec := json.NewDecoder(resp.Body)
			dec.DisallowUnknownFields()
			if err = dec.Decode(&body); err != nil {
				return body, nil, err
			}
			if resp.StatusCode != wantStatus {
				return body, nil, fmt.Errorf("registration HTTP %d code %s", resp.StatusCode, body.Error.Code)
			}
			return body, resp.Cookies(), nil
		}
		failed, cookies, err := register("rollback", http.StatusServiceUnavailable)
		if err != nil {
			return err
		}
		if len(cookies) != 0 || failed.Error.Code != "accounts.service_unavailable" || failed.Data.AccountID != "" {
			return errors.New("failed registration issued a session or exposed a non-public failure")
		}
		if err = available(true); err != nil {
			return err
		}
		afterFailure, err := readState()
		if err != nil {
			return err
		}
		if afterFailure != (state{UID: 1}) {
			return errors.New("compensation must retain only the allocated UID")
		}
		if err = in.Proofs.VerifyEmail(ctx, "rollback@example.test", "123456", "registration"); err == nil {
			return errors.New("failed registration left a reusable proof")
		}
		registered, cookies, err := register("accepted", http.StatusCreated)
		if err != nil {
			return err
		}
		saved, err := readState()
		if err != nil {
			return err
		}
		if saved.UUID == "" || saved.UUID != registered.Data.AccountID || registered.Data.UID != 2 || saved.UID != registered.Data.UID ||
			saved.SessionID == "" || saved.SessionID != registered.Data.SessionID || registered.Data.ExpiresAt == "" || !saved.Claimed || saved.Name != "accepted" {
			return errors.New("public registration disagrees with committed identity")
		}
		if len(cookies) != 1 || cookies[0].Name != "dokidoki_session" || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode ||
			cookies[0].Value == "" || tokenHash(cookies[0].Value) != saved.TokenHash {
			return errors.New("unexpected registration cookie")
		}
		if err = available(false); err != nil {
			return err
		}
		fmt.Println("committed")
		return nil
	}})
}

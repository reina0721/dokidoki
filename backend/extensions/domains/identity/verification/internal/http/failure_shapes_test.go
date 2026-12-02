package factorhttp_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestFactorHTTPFailureShapes(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	site := fixtures.Start(t, "dev", db)
	client := site.Client()
	tests := []struct {
		method, path string
		flags        []string
	}{
		{http.MethodGet, "/user/checkUserHave2FAByEmail", []string{"have2FA"}},
		{http.MethodGet, "/user/checkUserHave2FAByUUID", []string{"have2FA"}},
		{http.MethodPost, "/user/createTotpAuthenticator", []string{"isExists"}},
		{http.MethodPost, "/user/createEmailAuthenticator", []string{"isExists"}},
		{http.MethodPost, "/user/confirmUserTotpAuthenticator", nil},
		{http.MethodDelete, "/user/deleteTotpAuthenticatorByTotpVerificationCodeController", nil},
		{http.MethodDelete, "/user/deleteUserEmailAuthenticator", nil},
		{http.MethodPost, "/user/sendGeneralEmailVerificationCode", []string{"isCoolingDown", "isMaxDailyCreateAttempts", "isMaxDailyVerifierAttempts"}},
		{http.MethodPost, "/user/sendGeneral2FAEmailVerificationCode", []string{"isCoolingDown", "isMaxDailyCreateAttempts", "isMaxDailyVerifierAttempts", "isUsingOtherVerificationMethodOtherThanEmail"}},
	}
	for _, tc := range tests {
		req, err := http.NewRequestWithContext(t.Context(), tc.method, site.URL+tc.path, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var r map[string]any
		err = json.NewDecoder(resp.Body).Decode(&r)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 {
			t.Fatal(tc.path, err, resp.StatusCode)
		}
		if len(r) != 2+len(tc.flags) || r["success"] != false || r["message"] == "" {
			t.Fatalf("%s: unexpected keys %v", tc.path, r)
		}
		for _, flag := range tc.flags {
			if r[flag] != false {
				t.Errorf("%s: expected false field %q", tc.path, flag)
			}
		}
	}
}

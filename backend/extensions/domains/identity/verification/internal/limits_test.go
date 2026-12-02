package settings

import (
	"errors"
	"strings"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestVerificationConfig(t *testing.T) {
	values := section{"MONGODB_NAME": "test", "MONGODB_URI": "mongodb://localhost", "GENERAL_2FA_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS": "32", "GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS": "90000", "GENERAL_2FA_TOTP_VERIFICATION_CODE_MAX_VERIFIER_COOLINGDOWN_MILLISECONDS": "3600000", "TOTP_ADDITIONAL_WINDOWS": "0"}
	v, err := Load(t.Context(), values)

	if err != nil || v.Email.Creates != 3 || v.FactorEmail.Creates != 5 || v.Email.TTL != 90*time.Second || v.FactorEmail.Cooldown != 32*time.Second || v.TOTPLock != time.Hour || v.TOTPWindow != 1 {
		t.Fatal(v, err)
	}
	values["GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS"] = "invalid"
	if _, err := Load(t.Context(), values); err == nil {
		t.Fatal("invalid verification setting accepted")
	}
}
func TestPrefixedErrors(t *testing.T) {
	for _, k := range []string{"GENERAL_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS", "GENERAL_2FA_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS", "TOTP_ADDITIONAL_WINDOWS"} {
		for _, value := range []string{"private-invalid-input", "-2"} {
			_, err := Load(t.Context(), section{k: value})
			var f *configport.FieldError
			if !errors.As(err, &f) || f.Field != k || strings.Contains(err.Error(), value) {
				t.Error(k)
			}
		}
	}
}

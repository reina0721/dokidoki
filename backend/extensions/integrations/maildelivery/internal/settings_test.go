package smtpconfig

import (
	"testing"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestSettings(t *testing.T) {
	v, err := Load(t.Context(), section{"SMTP_ENDPOINT": "test", "SMTP_PORT": "25", "SMTP_USER_NAME": "test-user", "SMTP_PASSWORD": "test-password", "DOKIDOKI_EMAIL_SENDER_ADDRESS": "from@example.test"})
	if err != nil || v.Host != "test" || v.Port != "25" || v.Username != "test-user" || v.Password != "test-password" || v.From != "from@example.test" {
		t.Fatal("Settings field selection changed", err)
	}
}

func TestSenderPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input section
		from  string
	}{
		{"canonical wins", section{"DOKIDOKI_EMAIL_SENDER_ADDRESS": "canonical@example.test", "*_EMAIL_SENDER_ADDRESS": "other@example.test"}, "canonical@example.test"},
		{"explicit empty uses old address", section{"DOKIDOKI_EMAIL_SENDER_ADDRESS": "", "*_EMAIL_SENDER_ADDRESS": "old@example.test"}, "old@example.test"},
		{"missing canonical uses old address", section{"*_EMAIL_SENDER_ADDRESS": "old@example.test"}, "old@example.test"},
		{"no resolved address", section{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings, err := Load(t.Context(), tc.input)
			if err != nil || settings.From != tc.from {
				t.Fatal("sender selection changed", err)
			}
		})
	}
}

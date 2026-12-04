package smtpconfig

import (
	"testing"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestSettings(t *testing.T) {
	v, err := Load(t.Context(), section{"SMTP_ENDPOINT": "test", "SMTP_PORT": "25", "SMTP_USER_NAME": "test-user", "SMTP_PASSWORD": "test-password", "DOKIDOKI_EMAIL_SENDER_ADDRESS": "from@example.test"})
	if err != nil || v.Host != "test" || v.Port != "25" || v.Username != "test-user" || v.Password != "test-password" || v.From != "from@example.test" {
		t.Fatal("SMTP field selection changed", err)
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

func TestNewSenderMatchesTheEffectiveLegacySelection(t *testing.T) {
	for _, v := range []struct {
		in       section
		want     string
		conflict bool
	}{
		{section{"MAIL_FROM_ADDRESS": "only"}, "only", false},
		{section{"MAIL_FROM_ADDRESS": "", "DOKIDOKI_EMAIL_SENDER_ADDRESS": ""}, "", false},
		{section{"MAIL_FROM_ADDRESS": "new", "DOKIDOKI_EMAIL_SENDER_ADDRESS": ""}, "", true},
		{section{"MAIL_FROM_ADDRESS": "canonical", "DOKIDOKI_EMAIL_SENDER_ADDRESS": "canonical", "*_EMAIL_SENDER_ADDRESS": "other"}, "canonical", false},
		{section{"MAIL_FROM_ADDRESS": "alias", "DOKIDOKI_EMAIL_SENDER_ADDRESS": "", "*_EMAIL_SENDER_ADDRESS": "alias"}, "alias", false},
		{section{"MAIL_FROM_ADDRESS": "new", "*_EMAIL_SENDER_ADDRESS": "old"}, "", true},
		{section{"MAIL_FROM_ADDRESS": "", "*_EMAIL_SENDER_ADDRESS": ""}, "", true},
	} {
		cfg, e := Load(t.Context(), v.in)
		if v.conflict {
			if e == nil || e.Error() != "invalid configuration field MAIL_FROM_ADDRESS" {
				t.Fatal("expected field-only conflict", e)
			}
		} else if e != nil || cfg.From != v.want {
			t.Fatal(cfg.From, e)
		}
	}
}

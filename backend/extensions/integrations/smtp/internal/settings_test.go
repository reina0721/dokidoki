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

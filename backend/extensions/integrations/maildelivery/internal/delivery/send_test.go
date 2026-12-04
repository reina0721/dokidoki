package delivery

import (
	"crypto/tls"
	"testing"

	smtpconfig "github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery/internal"
)

func TestMissingSettingsFailOnDelivery(t *testing.T) {
	m := New(smtpconfig.SMTP{})
	if m.TLS.MinVersion != tls.VersionTLS12 {
		t.Fatal("weak TLS")
	}
	if err := m.SendVerification(t.Context(), "to@example.test", "subject", "content"); err == nil || err.Error() != "SMTP configuration is incomplete" {
		t.Fatal(err)
	}
}

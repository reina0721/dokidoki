package webpush_test

import (
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	webpushext "github.com/reina0721/dokidoki/backend/extensions/integrations/webpush"
)

func TestLoadAndBindDefaultDisabled(t *testing.T) {
	cfg, err := webpushext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s, err := webpushext.Bind(webpushext.Inputs{Settings: cfg})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	ch := s.Channels()
	if ch.WebPush || ch.APNs || ch.FCM {
		t.Fatalf("expected all channels disabled by default, got %+v", ch)
	}
	if s.VAPIDPublicKey() != "" {
		t.Fatalf("expected empty VAPID public key, got %q", s.VAPIDPublicKey())
	}
}

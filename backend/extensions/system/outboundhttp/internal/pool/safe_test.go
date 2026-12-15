package pool

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
)

type noopObserver struct{}

func (noopObserver) Start(ctx context.Context, _ string) (context.Context, func(error)) {
	return ctx, func(error) {}
}
func (noopObserver) Active(context.Context, string, int64)                     {}
func (noopObserver) Record(context.Context, telemetry.Sample)                  {}
func (noopObserver) Extract(ctx context.Context, _, _ string) context.Context  { return ctx }
func (noopObserver) Inject(context.Context, string) string                     { return "" }

func TestIsPublicAddrAndSafeClientRejectsNonPublic(t *testing.T) {
	for _, blocked := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "100.64.0.1", "169.254.169.254", "::1", "fc00::1"} {
		if IsPublicAddr(netip.MustParseAddr(blocked)) {
			t.Fatalf("expected %s to be blocked", blocked)
		}
	}
	if !IsPublicAddr(netip.MustParseAddr("93.184.216.34")) {
		t.Fatal("expected public IPv4 to be permitted")
	}
	sc := NewSafeClient(nil)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://example.com/", nil)
	if _, err := sc.Do(req); err == nil {
		t.Fatal("expected http scheme rejection")
	}
	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://127.0.0.1/", nil)
	if _, err := sc.Do(req2); err == nil {
		t.Fatal("expected loopback IP rejection")
	}
}

func TestSafeClientPreservesSocketDialControlThroughObservedTransport(t *testing.T) {
	base := &http.Client{Transport: Observe(http.DefaultTransport.(*http.Transport).Clone(), noopObserver{})}
	sc := NewSafeClient(base)

	srt, ok := sc.client.Transport.(safeRoundTripper)
	if !ok {
		t.Fatalf("expected safeRoundTripper, got %T", sc.client.Transport)
	}
	obs, ok := srt.next.(*observedTransport)
	if !ok {
		t.Fatalf("expected *observedTransport beneath safeRoundTripper, got %T", srt.next)
	}
	ht, ok := obs.next.(*http.Transport)
	if !ok || ht.DialContext == nil {
		t.Fatalf("expected cloned *http.Transport with SSRF DialContext attached, got %T", obs.next)
	}
	// Invoke DialContext directly against 127.0.0.1:443 to prove socket-level Control blocks DNS-rebinding TOCTOU.
	conn, err := ht.DialContext(context.Background(), "tcp", "127.0.0.1:443")
	if conn != nil {
		_ = conn.Close()
	}
	if !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("expected socket-level DialContext Control to fail with ErrBlockedAddress, got %v", err)
	}
}

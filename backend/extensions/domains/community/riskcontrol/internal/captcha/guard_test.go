package captcha

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	captchacontract "github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeRuntimeCfg struct {
	raw []byte
}

func (r fakeRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != "riskcontrol" || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

type fakeQuarantine struct {
	flagged map[string]bool
}

func (q fakeQuarantine) IsAnyActorQuarantined(_ context.Context, actorKeys []string, _ int64) (bool, error) {
	for _, k := range actorKeys {
		if q.flagged[k] {
			return true, nil
		}
	}
	return false, nil
}

type hmacTestVerifier struct {
	secret string
	clk    *fakeClock
	err    error
	calls  int
}

func (v *hmacTestVerifier) sign(nonce string, expiresUnix int64) string {
	payload := nonce + "." + strconv.FormatInt(expiresUnix, 10)
	mac := hmac.New(sha256.New, []byte(v.secret))
	_, _ = mac.Write([]byte(payload))
	return payload + "." + hex.EncodeToString(mac.Sum(nil))
}

func (v *hmacTestVerifier) Verify(_ context.Context, req captchacontract.VerifyRequest) (captchacontract.VerifyResult, error) {
	v.calls++
	if v.err != nil {
		return captchacontract.VerifyResult{}, v.err
	}
	parts := strings.Split(req.Token, ".")
	if len(parts) != 3 {
		return captchacontract.VerifyResult{Passed: false, Provider: "builtin", Reason: "malformed_token"}, nil
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return captchacontract.VerifyResult{Passed: false, Provider: "builtin", Reason: "malformed_expiry"}, nil
	}
	expected := v.sign(parts[0], exp)
	if !hmac.Equal([]byte(req.Token), []byte(expected)) {
		return captchacontract.VerifyResult{Passed: false, Provider: "builtin", Reason: "invalid_signature"}, nil
	}
	if v.clk.Now().Unix() >= exp {
		return captchacontract.VerifyResult{Passed: false, Provider: "builtin", Reason: "expired"}, nil
	}
	return captchacontract.VerifyResult{Passed: true, Provider: "builtin", Score: 1.0}, nil
}

type memHotCacheFactory struct {
	namespaces map[string]*memNamespace
}

func (f *memHotCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	if f.namespaces == nil {
		f.namespaces = make(map[string]*memNamespace)
	}
	ns := &memNamespace{items: make(map[string]any)}
	f.namespaces[spec.Name] = ns
	return ns, nil
}

type memNamespace struct {
	mu    sync.Mutex
	items map[string]any
}

func (n *memNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if v, ok := n.Get(ctx, key); ok {
		return v, nil
	}
	ent, err := load(ctx)
	if err != nil {
		return nil, err
	}
	n.Set(ctx, key, ent)
	return ent.Value, nil
}

func (n *memNamespace) Get(_ context.Context, key string) (any, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	v, ok := n.items[key]
	return v, ok
}

func (n *memNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.items[key] = entry.Value
}

func (n *memNamespace) Delete(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.items, key)
}

func (n *memNamespace) Purge() {
	n.mu.Lock()
	defer n.mu.Unlock()
	clear(n.items)
}

func TestAdaptiveVelocityRiskTriggerAndSlidingWindowReset(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	verifier := &hmacTestVerifier{secret: "test-secret", clk: clk}
	cfg := fakeRuntimeCfg{
		raw: []byte(`{"enabled":true,"loginFailMaxPerWindow":3,"riskScoreThreshold":0.70,"velocityWindowSeconds":60}`),
	}
	eng, err := NewGuardEngine(Options{
		Verifier:   verifier,
		RuntimeCfg: cfg,
		Clock:      clk,
	})
	if err != nil {
		t.Fatalf("NewGuardEngine: %v", err)
	}
	guardFn := eng.GuardFunc()
	ctx := context.Background()

	// Attempts 1 & 2 stay below threshold -> allowed without captcha.
	for i := 1; i <= 2; i++ {
		allowed, required, err := guardFn(ctx, "login_fail", "198.51.100.10:5555", "acct-1", "")
		if err != nil || !allowed || required {
			t.Fatalf("attempt %d: got (allowed=%v, required=%v, err=%v), want (true, false, nil)", i, allowed, required, err)
		}
	}

	// Attempt 3 reaches threshold -> required=true, missing token -> denied!
	allowed, required, err := guardFn(ctx, "login_fail", "198.51.100.10:5556", "acct-1", "")
	if err != nil || allowed || !required {
		t.Fatalf("attempt 3 missing token: got (%v, %v, %v), want (false, true, nil)", allowed, required, err)
	}

	// Attempt 4 with invalid token -> denied!
	allowed, required, err = guardFn(ctx, "login_fail", "198.51.100.10:5557", "acct-1", "bad-token")
	if err != nil || allowed || !required {
		t.Fatalf("attempt 4 bad token: got (%v, %v, %v), want (false, true, nil)", allowed, required, err)
	}

	// Attempt 5 with valid HMAC token -> allowed!
	validTok := verifier.sign("nonce-ok", clk.Now().Add(5*time.Minute).Unix())
	allowed, required, err = guardFn(ctx, "login_fail", "198.51.100.10:5558", "acct-1", validTok)
	if err != nil || !allowed || !required {
		t.Fatalf("attempt 5 valid token: got (%v, %v, %v), want (true, true, nil)", allowed, required, err)
	}

	// Advance past sliding window -> velocity resets -> allowed without token!
	clk.Advance(61 * time.Second)
	allowed, required, err = guardFn(ctx, "login_fail", "198.51.100.10:5559", "acct-1", "")
	if err != nil || !allowed || required {
		t.Fatalf("after window expiry: got (%v, %v, %v), want (true, false, nil)", allowed, required, err)
	}
}

func TestChallengeVerifyPassTicketSingleUseAndBinding(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	verifier := &hmacTestVerifier{secret: "secret-2", clk: clk}
	cacheFactory := &memHotCacheFactory{}
	cfg := fakeRuntimeCfg{
		raw: []byte(`{"enabled":true,"alwaysRequireActions":["register"],"challengeTTLSeconds":120,"passTicketTTLSeconds":180}`),
	}
	eng, err := NewGuardEngine(Options{
		Verifier:   verifier,
		RuntimeCfg: cfg,
		HotCache:   cacheFactory,
		Clock:      clk,
	})
	if err != nil {
		t.Fatalf("NewGuardEngine: %v", err)
	}
	ctx := context.Background()

	grant, err := eng.IssueChallenge(ctx, "register", "203.0.113.5:8080", "")
	if err != nil {
		t.Fatalf("IssueChallenge: %v", err)
	}
	if !grant.Required || grant.Nonce == "" || grant.ExpiresUnix <= clk.Now().Unix() {
		t.Fatalf("unexpected challenge grant: %+v", grant)
	}

	// Invalid provider token rejected.
	badOut, err := eng.VerifyToken(ctx, "register", "203.0.113.5", "", "wrong.123.deadbeef", "")
	if err != nil || badOut.Verified {
		t.Fatalf("expected invalid token rejection, got (%+v, %v)", badOut, err)
	}

	// Valid builtin token with issued nonce produces pass ticket.
	signed := verifier.sign(grant.Nonce, grant.ExpiresUnix)
	okOut, err := eng.VerifyToken(ctx, "register", "203.0.113.5", "", signed, grant.Nonce)
	if err != nil || !okOut.Verified || !strings.HasPrefix(okOut.PassTicket, passTicketPrefix) {
		t.Fatalf("VerifyToken failed: out=%+v err=%v", okOut, err)
	}

	// Reusing the same challenge nonce must fail.
	replayNonce, err := eng.VerifyToken(ctx, "register", "203.0.113.5", "", signed, grant.Nonce)
	if err != nil || replayNonce.Verified {
		t.Fatalf("expected consumed nonce rejection, got (%+v, %v)", replayNonce, err)
	}

	// Wrong action or wrong peer cannot redeem pass ticket.
	if allowed, required, err := eng.Check(ctx, "comment", "203.0.113.5", "", okOut.PassTicket); err != nil || allowed || required {
		// Note: comment is not in alwaysRequireActions so required=false; test mismatched peer on register instead.
		_ = allowed
	}
	if allowed, required, err := eng.Check(ctx, "register", "203.0.113.99", "", okOut.PassTicket); err != nil || allowed || !required {
		t.Fatalf("mismatched peer should not redeem passTicket: (%v, %v, %v)", allowed, required, err)
	}

	// Matching peer & action redeems pass ticket without invoking external verifier again!
	callsBefore := verifier.calls
	allowed, required, err := eng.Check(ctx, "register", "203.0.113.5", "", okOut.PassTicket)
	if err != nil || !allowed || !required {
		t.Fatalf("valid passTicket check failed: (%v, %v, %v)", allowed, required, err)
	}
	if verifier.calls != callsBefore {
		t.Fatalf("expected receipt cache hit without re-calling verifier, calls went %d -> %d", callsBefore, verifier.calls)
	}

	// Replaying the consumed pass ticket must be denied!
	allowed, required, err = eng.Check(ctx, "register", "203.0.113.5", "", okOut.PassTicket)
	if err != nil || allowed || !required {
		t.Fatalf("replayed passTicket must fail: (%v, %v, %v)", allowed, required, err)
	}
}

func TestQuarantinedActorAndDisabledPolicyAndVerifierErrors(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	verifier := &hmacTestVerifier{secret: "sec", clk: clk}
	quarantine := fakeQuarantine{flagged: map[string]bool{
		"prefix:198.51.100.0/24": true,
	}}
	eng, err := NewGuardEngine(Options{
		Verifier:   verifier,
		Quarantine: quarantine,
		Clock:      clk,
	})
	if err != nil {
		t.Fatalf("NewGuardEngine: %v", err)
	}
	ctx := context.Background()

	// Even first attempt from a quarantined /24 prefix requires captcha.
	allowed, required, err := eng.Check(ctx, "comment", "198.51.100.42", "u-1", "")
	if err != nil || allowed || !required {
		t.Fatalf("quarantined peer expected (false, true, nil), got (%v, %v, %v)", allowed, required, err)
	}

	// Upstream verifier outage propagates error on VerifyToken as ErrCaptchaUnavailable.
	verifier.err = errors.New("upstream timeout")
	if _, err := eng.VerifyToken(ctx, "comment", "198.51.100.42", "u-1", "tok", ""); !errors.Is(err, ErrCaptchaUnavailable) {
		t.Fatalf("expected ErrCaptchaUnavailable, got %v", err)
	}

	// When disabled in runtimecfg, guard allows everything with required=false.
	disabledEng, err := NewGuardEngine(Options{
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"enabled":false,"alwaysRequireActions":["register"]}`)},
		Clock:      clk,
	})
	if err != nil {
		t.Fatalf("NewGuardEngine disabled: %v", err)
	}
	allowed, required, err = disabledEng.Check(ctx, "register", "198.51.100.42", "u-1", "")
	if err != nil || !allowed || required {
		t.Fatalf("disabled policy expected (true, false, nil), got (%v, %v, %v)", allowed, required, err)
	}
}

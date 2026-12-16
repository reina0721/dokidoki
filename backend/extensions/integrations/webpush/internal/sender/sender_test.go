package sender

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/golang-jwt/jwt/v5"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func generateECDSAP8PEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func generateRSAPEM(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func generateBrowserSubscription(t *testing.T, endpoint string) push.WebSubscription {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubBytes := elliptic.Marshal(elliptic.P256(), priv.PublicKey.X, priv.PublicKey.Y)
	authSecret := make([]byte, 16)
	if _, err := rand.Read(authSecret); err != nil {
		t.Fatal(err)
	}
	return push.WebSubscription{
		Endpoint: endpoint,
		P256dh:   base64.RawURLEncoding.EncodeToString(pubBytes),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
	}
}

func TestChannelsReportingAndUnconfiguredGracefulErrors(t *testing.T) {
	cfg, err := Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	adapter := New(cfg, &http.Client{}, nil)
	if got := adapter.Channels(); got.WebPush || got.APNs || got.FCM {
		t.Fatalf("expected all channels false when unconfigured, got %+v", got)
	}
	if err := adapter.SendWeb(t.Context(), push.WebSubscription{Endpoint: "https://push.example/1", P256dh: "a", Auth: "b"}, push.WebMessage{Title: "Hi"}); !errors.Is(err, ErrChannelNotConfigured) {
		t.Fatalf("SendWeb unconfigured = %v, want ErrChannelNotConfigured", err)
	}
	if err := adapter.SendDevice(t.Context(), push.DeviceMessage{Platform: "ios", Token: "tok"}); !errors.Is(err, ErrChannelNotConfigured) {
		t.Fatalf("SendDevice ios unconfigured = %v, want ErrChannelNotConfigured", err)
	}
	if err := adapter.SendDevice(t.Context(), push.DeviceMessage{Platform: "android", Token: "tok"}); !errors.Is(err, ErrChannelNotConfigured) {
		t.Fatalf("SendDevice android unconfigured = %v, want ErrChannelNotConfigured", err)
	}
	if err := adapter.SendDevice(t.Context(), push.DeviceMessage{Platform: "desktop", Token: "tok"}); !errors.Is(err, ErrChannelNotConfigured) {
		t.Fatalf("SendDevice desktop unconfigured = %v, want ErrChannelNotConfigured", err)
	}
	if err := adapter.SendDevice(t.Context(), push.DeviceMessage{Platform: "windows", Token: "tok"}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("SendDevice unsupported = %v, want ErrUnsupportedPlatform", err)
	}

	// Partial / malformed PEM must not panic and must report disabled.
	badPEMCfg, err := Load(t.Context(), configport.Values{
		"PUSH_APNS_KEY_ID":         "K1",
		"PUSH_APNS_TEAM_ID":        "T1",
		"PUSH_APNS_BUNDLE_ID":      "com.dokidoki.app",
		"PUSH_APNS_AUTH_KEY_PEM":   "not-a-pem",
		"PUSH_FCM_PROJECT_ID":      "proj",
		"PUSH_FCM_CLIENT_EMAIL":    "svc@proj.iam.gserviceaccount.com",
		"PUSH_FCM_PRIVATE_KEY_PEM": "not-a-pem",
	})
	if err != nil {
		t.Fatalf("Load bad PEM: %v", err)
	}
	badAdapter := New(badPEMCfg, &http.Client{}, nil)
	if ch := badAdapter.Channels(); ch.APNs || ch.FCM {
		t.Fatalf("expected APNs/FCM false on invalid PEM, got %+v", ch)
	}
}

func TestWebPushVAPIDDeliveryMockHTTP(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}

	var gotAuth, gotEncoding, gotTTL, gotTopic string
	var gotBodyLen int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotEncoding = r.Header.Get("Content-Encoding")
		gotTTL = r.Header.Get("TTL")
		gotTopic = r.Header.Get("Topic")
		body, _ := io.ReadAll(r.Body)
		gotBodyLen = len(body)
		if r.URL.Path == "/gone" {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	cfg, err := Load(t.Context(), configport.Values{
		"PUSH_VAPID_PUBLIC_KEY":  pub,
		"PUSH_VAPID_PRIVATE_KEY": priv,
		"PUSH_VAPID_SUBJECT":     "mailto:ops@dokidoki.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter := New(cfg, srv.Client(), fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)})
	if !adapter.Channels().WebPush || adapter.VAPIDPublicKey() != pub {
		t.Fatalf("expected WebPush enabled with pub key")
	}

	sub := generateBrowserSubscription(t, srv.URL+"/sub/123")
	err = adapter.SendWeb(t.Context(), sub, push.WebMessage{
		Title: "New Comment",
		Body:  "Someone replied to your video",
		URL:   "/video/42",
		Tag:   "reply-42",
		Data:  map[string]string{"kind": "reply"},
	})
	if err != nil {
		t.Fatalf("SendWeb: %v", err)
	}
	if !strings.HasPrefix(gotAuth, "vapid t=") || !strings.Contains(gotAuth, ", k="+pub) {
		t.Fatalf("unexpected VAPID Authorization header: %q", gotAuth)
	}
	if gotEncoding != "aes128gcm" || gotTTL != "300" || gotTopic != "reply-42" || gotBodyLen == 0 {
		t.Fatalf("unexpected WebPush headers/body: encoding=%q ttl=%q topic=%q bodyLen=%d", gotEncoding, gotTTL, gotTopic, gotBodyLen)
	}

	// Verify 410 Gone returns ErrSubscriptionGone
	goneSub := generateBrowserSubscription(t, srv.URL+"/gone")
	if err := adapter.SendWeb(t.Context(), goneSub, push.WebMessage{Title: "Hi"}); !errors.Is(err, ErrSubscriptionGone) {
		t.Fatalf("expected ErrSubscriptionGone on 410, got %v", err)
	}
}

func TestFCMOAuth2AndSendDeviceMockHTTP(t *testing.T) {
	rsaKey, rsaPEM := generateRSAPEM(t)
	apnsPEM := generateECDSAP8PEM(t)

	var oauthCalls atomic.Int32
	var sendAuth string
	var sendPath string
	var sendPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			oauthCalls.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if r.FormValue("grant_type") != fcmGrantType {
				t.Errorf("unexpected grant_type: %s", r.FormValue("grant_type"))
			}
			assertion := r.FormValue("assertion")
			tok, err := jwt.Parse(assertion, func(_ *jwt.Token) (any, error) {
				return &rsaKey.PublicKey, nil
			}, jwt.WithTimeFunc(func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) }))
			if err != nil || !tok.Valid {
				t.Errorf("invalid FCM JWT assertion: %v", err)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "ya29.test-token",
				"expires_in":   3600,
			})
		case "/v1/projects/dokidoki-prod/messages:send":
			sendAuth = r.Header.Get("Authorization")
			sendPath = r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&sendPayload)
			if m, ok := sendPayload["message"].(map[string]any); ok && m["token"] == "fcm-unregistered-token" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":{"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"projects/dokidoki-prod/messages/1"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg, err := Load(t.Context(), configport.Values{
		"PUSH_APNS_KEY_ID":         "KEY123",
		"PUSH_APNS_TEAM_ID":        "TEAM456",
		"PUSH_APNS_BUNDLE_ID":      "com.dokidoki.ios",
		"PUSH_APNS_AUTH_KEY_PEM":   strings.ReplaceAll(apnsPEM, "\n", `\n`),
		"PUSH_APNS_PRODUCTION":     "true",
		"PUSH_FCM_PROJECT_ID":      "dokidoki-prod",
		"PUSH_FCM_CLIENT_EMAIL":    "fcm@dokidoki-prod.iam.gserviceaccount.com",
		"PUSH_FCM_PRIVATE_KEY_PEM": rsaPEM,
		"PUSH_FCM_TOKEN_URL":       srv.URL + "/oauth/token",
		"PUSH_FCM_API_BASE":        srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter := New(cfg, srv.Client(), fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)})
	ch := adapter.Channels()
	if !ch.APNs || !ch.FCM || ch.WebPush {
		t.Fatalf("unexpected channels status: %+v", ch)
	}

	badge := 3
	msg := push.DeviceMessage{
		Platform: "android",
		Token:    "fcm-device-token-1",
		Title:    "Live Started",
		Body:     "Creator went live!",
		Badge:    &badge,
		Data:     map[string]string{"roomId": "99"},
	}
	if err := adapter.SendDevice(t.Context(), msg); err != nil {
		t.Fatalf("SendDevice 1: %v", err)
	}
	// Second send should reuse cached OAuth2 token.
	if err := adapter.SendDevice(t.Context(), msg); err != nil {
		t.Fatalf("SendDevice 2: %v", err)
	}
	if oauthCalls.Load() != 1 {
		t.Fatalf("expected 1 cached OAuth2 token call, got %d", oauthCalls.Load())
	}
	if sendAuth != "Bearer ya29.test-token" || sendPath != "/v1/projects/dokidoki-prod/messages:send" {
		t.Fatalf("unexpected FCM send request: auth=%q path=%q", sendAuth, sendPath)
	}
	m, ok := sendPayload["message"].(map[string]any)
	if !ok || m["token"] != "fcm-device-token-1" {
		t.Fatalf("unexpected FCM payload: %+v", sendPayload)
	}

	// Desktop platform routes through FCM cleanly, and unregistered tokens return push.ErrSubscriptionGone.
	if err := adapter.SendDevice(t.Context(), push.DeviceMessage{
		Platform: "desktop",
		Token:    "fcm-desktop-token-1",
		Title:    "Desktop Ping",
		Body:     "Hello Desktop",
	}); err != nil {
		t.Fatalf("SendDevice desktop: %v", err)
	}
	if err := adapter.SendDevice(t.Context(), push.DeviceMessage{
		Platform: "desktop",
		Token:    "fcm-unregistered-token",
		Title:    "Stale",
		Body:     "Gone",
	}); !errors.Is(err, push.ErrSubscriptionGone) {
		t.Fatalf("expected push.ErrSubscriptionGone for unregistered FCM token, got %v", err)
	}

	// Verify APNs payload builder includes badge and custom fields without overwriting aps.
	apnsBytes, err := buildAPNsPayload(push.DeviceMessage{
		Platform: "ios",
		Token:    "abc",
		Title:    "Alert",
		Body:     "Hello",
		Badge:    &badge,
		Data:     map[string]string{"videoId": "7", "aps": "blocked"},
	})
	if err != nil {
		t.Fatalf("buildAPNsPayload: %v", err)
	}
	var apnsDoc map[string]any
	if err := json.Unmarshal(apnsBytes, &apnsDoc); err != nil {
		t.Fatal(err)
	}
	if apnsDoc["videoId"] != "7" {
		t.Fatalf("missing custom field in APNs payload: %+v", apnsDoc)
	}
	apsMap, ok := apnsDoc["aps"].(map[string]any)
	if !ok || apsMap["badge"] != float64(3) {
		t.Fatalf("unexpected aps block: %+v", apnsDoc["aps"])
	}
}

type stubSafeWebDoer struct {
	client *http.Client
	calls  atomic.Int32
}

func (s *stubSafeWebDoer) DoNoRedirect(req *http.Request) (*http.Response, error) {
	s.calls.Add(1)
	noRedir := *s.client
	noRedir.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return noRedir.Do(req)
}

func TestWebPushSafeClientEnforcesHTTPSAndBlocksRedirects(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}

	var redirectedTargetHit atomic.Bool
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			w.Header().Set("Location", "http://169.254.169.254/latest/meta-data/")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/secret":
			redirectedTargetHit.Store(true)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer tlsSrv.Close()

	cfg, err := Load(t.Context(), configport.Values{
		"PUSH_VAPID_PUBLIC_KEY":  pub,
		"PUSH_VAPID_PRIVATE_KEY": priv,
		"PUSH_VAPID_SUBJECT":     "mailto:ops@dokidoki.example",
	})
	if err != nil {
		t.Fatal(err)
	}

	safeStub := &stubSafeWebDoer{client: tlsSrv.Client()}
	adapter := New(cfg, nil, fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}).WithSafeWebClient(safeStub)

	// 1. Plain HTTP endpoint must be rejected before any network call when SafeWebClient is wired.
	httpSub := generateBrowserSubscription(t, "http://push.example/sub/insecure")
	if err := adapter.SendWeb(t.Context(), httpSub, push.WebMessage{Title: "Hi"}); !errors.Is(err, ErrInvalidSubscription) {
		t.Fatalf("expected ErrInvalidSubscription for http:// endpoint, got %v", err)
	}
	if safeStub.calls.Load() != 0 {
		t.Fatalf("expected 0 network calls for rejected http:// endpoint, got %d", safeStub.calls.Load())
	}

	// 2. 307 redirect to internal metadata IP must not be followed and must fail delivery.
	redirSub := generateBrowserSubscription(t, tlsSrv.URL+"/redirect")
	if err := adapter.SendWeb(t.Context(), redirSub, push.WebMessage{Title: "Hi"}); !errors.Is(err, ErrDeliveryFailed) {
		t.Fatalf("expected ErrDeliveryFailed on 307 redirect, got %v", err)
	}
	if redirectedTargetHit.Load() {
		t.Fatal("redirect target should never be followed by SafeWebClient")
	}

	// 3. Direct HTTPS delivery succeeds via SafeWebClient.DoNoRedirect.
	okSub := generateBrowserSubscription(t, tlsSrv.URL+"/ok")
	if err := adapter.SendWeb(t.Context(), okSub, push.WebMessage{Title: "Hi"}); err != nil {
		t.Fatalf("expected valid https WebPush delivery to succeed, got %v", err)
	}
}

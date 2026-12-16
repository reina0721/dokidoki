package sender

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sideshow/apns2"
	"github.com/sideshow/apns2/token"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const (
	fcmMessagingScope = "https://www.googleapis.com/auth/firebase.messaging"
	fcmGrantType      = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	maxResponseBytes  = 64 << 10
	defaultWebPushTTL = 300
	tokenExpirySkew   = 60 * time.Second
)

var (
	ErrChannelNotConfigured  = errors.New("push channel is not configured")
	ErrHTTPClientUnavailable = errors.New("push outbound HTTP client is unavailable")
	ErrInvalidSubscription   = errors.New("invalid web push subscription")
	ErrInvalidDeviceMessage  = errors.New("invalid mobile device push message")
	ErrUnsupportedPlatform   = errors.New("unsupported mobile push platform")
	ErrSubscriptionGone      = push.ErrSubscriptionGone
	ErrDeliveryFailed        = errors.New("push notification delivery failed")
)

type compiledState struct {
	settings   Settings
	apnsClient *apns2.Client
	fcmKey     *rsa.PrivateKey
}

type SafeWebDoer interface {
	DoNoRedirect(*http.Request) (*http.Response, error)
}

type noRedirectWebPushClient struct {
	safe SafeWebDoer
}

func (c noRedirectWebPushClient) Do(req *http.Request) (*http.Response, error) {
	return c.safe.DoNoRedirect(req)
}

type Adapter struct {
	base     Settings
	http     *http.Client
	webSafe  SafeWebDoer
	clock    clock.Source
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[Settings]
	liveSnap bool
	state    atomic.Pointer[compiledState]

	tokenMu     sync.Mutex
	fcmToken    string
	fcmTokenExp time.Time
	fcmCacheKey string
}

func compileState(s Settings) *compiledState {
	s = normalizeSettings(s)
	st := &compiledState{settings: s}
	if s.APNsKeyID != "" && s.APNsTeamID != "" && s.APNsBundleID != "" && s.APNsAuthKeyPEM != "" {
		if authKey, err := token.AuthKeyFromBytes([]byte(s.APNsAuthKeyPEM)); err == nil && authKey != nil {
			tok := &token.Token{
				AuthKey: authKey,
				KeyID:   s.APNsKeyID,
				TeamID:  s.APNsTeamID,
			}
			client := apns2.NewTokenClient(tok)
			if s.APNsProduction {
				client.Production()
			} else {
				client.Development()
			}
			st.apnsClient = client
		}
	}
	if s.FCMProjectID != "" && s.FCMClientEmail != "" && s.FCMPrivateKeyPEM != "" {
		if key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(s.FCMPrivateKeyPEM)); err == nil && key != nil {
			st.fcmKey = key
		}
	}
	return st
}

func New(s Settings, httpClient *http.Client, clk clock.Source) *Adapter {
	a := &Adapter{
		base:  normalizeSettings(s),
		http:  httpClient,
		clock: clk,
	}
	a.state.Store(compileState(a.base))
	return a
}

func (a *Adapter) WithSafeWebClient(safe SafeWebDoer) *Adapter {
	a.webSafe = safe
	return a
}

func (a *Adapter) WithGate(gate dependency.Gate) *Adapter {
	a.gate = gate
	return a
}

func (a *Adapter) WithRuntimeCfg(reader runtimecfg.Reader) *Adapter {
	a.reader = reader
	if reader == nil {
		return a
	}
	_, a.liveSnap = reader.(runtimecfg.SnapshotProvider)
	a.snap = runtimecfg.NewSnapshot(reader, Namespace, a.base)
	if a.liveSnap {
		a.state.Store(compileState(a.snap.Get()))
		a.snap.Watch(func(_, next Settings) {
			a.state.Store(compileState(next))
		})
	}
	return a
}

func (a *Adapter) activeState(ctx context.Context) *compiledState {
	if a.reader != nil && !a.liveSnap {
		if ctx == nil {
			ctx = context.Background()
		}
		if loaded, _, err := runtimecfg.Load(ctx, a.reader, Namespace, a.base); err == nil {
			norm := normalizeSettings(loaded)
			cur := a.state.Load()
			if cur != nil && cur.settings == norm {
				return cur
			}
			next := compileState(norm)
			a.state.Store(next)
			return next
		}
	}
	return a.state.Load()
}

func (a *Adapter) VAPIDPublicKey() string {
	return a.activeState(context.Background()).settings.VAPIDPublicKey
}

func (a *Adapter) Channels() push.ChannelStatus {
	st := a.activeState(context.Background())
	return push.ChannelStatus{
		WebPush: st.settings.VAPIDPublicKey != "" && st.settings.VAPIDPrivateKey != "",
		APNs:    st.apnsClient != nil && st.settings.APNsBundleID != "",
		FCM:     st.fcmKey != nil && st.settings.FCMProjectID != "" && st.settings.FCMClientEmail != "",
	}
}

func (a *Adapter) SendWeb(ctx context.Context, sub push.WebSubscription, msg push.WebMessage) (opErr error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	st := a.activeState(ctx)
	if st.settings.VAPIDPublicKey == "" || st.settings.VAPIDPrivateKey == "" {
		return ErrChannelNotConfigured
	}
	if a.webSafe == nil && a.http == nil {
		return ErrHTTPClientUnavailable
	}
	endpoint := strings.TrimSpace(sub.Endpoint)
	if !validHTTPURL(endpoint) || strings.TrimSpace(sub.P256dh) == "" || strings.TrimSpace(sub.Auth) == "" {
		return ErrInvalidSubscription
	}
	if a.webSafe != nil {
		parsed, parseErr := url.Parse(endpoint)
		if parseErr != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" {
			return ErrInvalidSubscription
		}
	}

	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, a.gate)
	if err != nil {
		return err
	}
	defer func() {
		finish(opErr != nil && !errors.Is(opErr, ErrSubscriptionGone) && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}

	var webClient webpush.HTTPClient = a.http
	if a.webSafe != nil {
		webClient = noRedirectWebPushClient{safe: a.webSafe}
	}
	subscriber := normalizeVAPIDSubscriber(st.settings.VAPIDSubject)
	opts := &webpush.Options{
		HTTPClient:      webClient,
		Subscriber:      subscriber,
		Topic:           strings.TrimSpace(msg.Tag),
		TTL:             defaultWebPushTTL,
		Urgency:         webpush.UrgencyNormal,
		VAPIDPublicKey:  st.settings.VAPIDPublicKey,
		VAPIDPrivateKey: st.settings.VAPIDPrivateKey,
		VapidExpiration: clock.Now(a.clock).Add(12 * time.Hour),
	}

	resp, err := webpush.SendNotificationWithContext(gatedCtx, payload, &webpush.Subscription{
		Endpoint: endpoint,
		Keys: webpush.Keys{
			P256dh: strings.TrimSpace(sub.P256dh),
			Auth:   strings.TrimSpace(sub.Auth),
		},
	}, opts)
	if err != nil {
		return transport.HTTPFailure(err, fmt.Errorf("%w: %v", ErrDeliveryFailed, err))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close() // Response body has been drained after delivery; close error cannot alter push result.
	}()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return fmt.Errorf("%w: status %d", ErrSubscriptionGone, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: webpush status %d", ErrDeliveryFailed, resp.StatusCode)
	}
	return nil
}

func (a *Adapter) SendDevice(ctx context.Context, msg push.DeviceMessage) (opErr error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(msg.Token) == "" {
		return ErrInvalidDeviceMessage
	}

	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, a.gate)
	if err != nil {
		return err
	}
	defer func() {
		finish(opErr != nil && !errors.Is(opErr, ErrSubscriptionGone) && !errors.Is(opErr, ErrChannelNotConfigured) && !errors.Is(opErr, ErrUnsupportedPlatform) && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	switch strings.ToLower(strings.TrimSpace(msg.Platform)) {
	case "ios":
		return a.sendAPNs(gatedCtx, msg)
	case "android", "desktop":
		return a.sendFCM(gatedCtx, msg)
	default:
		return ErrUnsupportedPlatform
	}
}

func (a *Adapter) sendAPNs(ctx context.Context, msg push.DeviceMessage) error {
	st := a.activeState(ctx)
	if st.apnsClient == nil || st.settings.APNsBundleID == "" {
		return ErrChannelNotConfigured
	}

	payload, err := buildAPNsPayload(msg)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}

	notification := &apns2.Notification{
		DeviceToken: strings.TrimSpace(msg.Token),
		Topic:       st.settings.APNsBundleID,
		PushType:    apns2.PushTypeAlert,
		Priority:    apns2.PriorityHigh,
		Payload:     payload,
	}

	resp, err := st.apnsClient.PushWithContext(ctx, notification)
	if err != nil {
		return transport.HTTPFailure(err, fmt.Errorf("%w: %v", ErrDeliveryFailed, err))
	}
	if !resp.Sent() {
		if resp.StatusCode == http.StatusGone ||
			resp.Reason == apns2.ReasonUnregistered ||
			resp.Reason == apns2.ReasonBadDeviceToken ||
			resp.Reason == apns2.ReasonDeviceTokenNotForTopic {
			return fmt.Errorf("%w: apns status %d (%s)", ErrSubscriptionGone, resp.StatusCode, resp.Reason)
		}
		return fmt.Errorf("%w: apns status %d (%s)", ErrDeliveryFailed, resp.StatusCode, resp.Reason)
	}
	return nil
}

func (a *Adapter) sendFCM(ctx context.Context, msg push.DeviceMessage) error {
	st := a.activeState(ctx)
	if st.fcmKey == nil || st.settings.FCMProjectID == "" || st.settings.FCMClientEmail == "" {
		return ErrChannelNotConfigured
	}
	if a.http == nil {
		return ErrHTTPClientUnavailable
	}

	bearer, err := a.fcmAccessToken(ctx, st)
	if err != nil {
		return err
	}

	body, err := buildFCMPayload(msg)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}

	endpoint := fmt.Sprintf("%s/v1/projects/%s/messages:send", st.settings.FCMAPIBase, url.PathEscape(st.settings.FCMProjectID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := a.http.Do(req)
	if err != nil {
		return transport.HTTPFailure(err, fmt.Errorf("%w: %v", ErrDeliveryFailed, err))
	}
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	_ = resp.Body.Close() // FCM delivery response body has been drained; close error cannot alter send outcome.

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone || strings.Contains(string(respBytes), "UNREGISTERED") {
		return fmt.Errorf("%w: fcm status %d", ErrSubscriptionGone, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: fcm status %d", ErrDeliveryFailed, resp.StatusCode)
	}
	return nil
}

func (a *Adapter) fcmAccessToken(ctx context.Context, st *compiledState) (string, error) {
	now := clock.Now(a.clock)
	cacheKey := st.settings.FCMProjectID + "\x00" + st.settings.FCMClientEmail + "\x00" + st.settings.FCMTokenURL + "\x00" + st.settings.FCMPrivateKeyPEM

	a.tokenMu.Lock()
	if a.fcmToken != "" && a.fcmCacheKey == cacheKey && now.Add(tokenExpirySkew).Before(a.fcmTokenExp) {
		tok := a.fcmToken
		a.tokenMu.Unlock()
		return tok, nil
	}
	a.tokenMu.Unlock()

	assertion, err := a.signFCMAssertion(st, now)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}

	form := url.Values{}
	form.Set("grant_type", fcmGrantType)
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, st.settings.FCMTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := a.http.Do(req)
	if err != nil {
		return "", transport.HTTPFailure(err, fmt.Errorf("%w: %v", ErrDeliveryFailed, err))
	}
	defer func() {
		// OAuth token response body has been bounded-decoded; closing releases the connection back to the pool.
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("%w: fcm oauth status %d", ErrDeliveryFailed, resp.StatusCode)
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&parsed); err != nil {
		return "", fmt.Errorf("%w: decode fcm oauth response: %v", ErrDeliveryFailed, err)
	}
	if strings.TrimSpace(parsed.AccessToken) == "" {
		return "", fmt.Errorf("%w: empty fcm access token", ErrDeliveryFailed)
	}

	ttl := time.Duration(parsed.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}

	a.tokenMu.Lock()
	a.fcmToken = parsed.AccessToken
	a.fcmTokenExp = now.Add(ttl)
	a.fcmCacheKey = cacheKey
	a.tokenMu.Unlock()

	return parsed.AccessToken, nil
}

func (a *Adapter) signFCMAssertion(st *compiledState, now time.Time) (string, error) {
	claims := jwt.MapClaims{
		"iss":   st.settings.FCMClientEmail,
		"sub":   st.settings.FCMClientEmail,
		"aud":   st.settings.FCMTokenURL,
		"scope": fcmMessagingScope,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	return tok.SignedString(st.fcmKey)
}

func normalizeVAPIDSubscriber(subject string) string {
	trimmed := strings.TrimSpace(subject)
	if trimmed == "" {
		return "push@dokidoki.local"
	}
	if strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	return strings.TrimPrefix(trimmed, "mailto:")
}

func buildAPNsPayload(msg push.DeviceMessage) ([]byte, error) {
	aps := map[string]any{
		"alert": map[string]string{
			"title": msg.Title,
			"body":  msg.Body,
		},
		"sound": "default",
	}
	if msg.Badge != nil {
		aps["badge"] = *msg.Badge
	}
	envelope := map[string]any{"aps": aps}
	for k, v := range msg.Data {
		if k != "aps" {
			envelope[k] = v
		}
	}
	return json.Marshal(envelope)
}

func buildFCMPayload(msg push.DeviceMessage) ([]byte, error) {
	message := map[string]any{
		"token": strings.TrimSpace(msg.Token),
		"notification": map[string]string{
			"title": msg.Title,
			"body":  msg.Body,
		},
	}
	if len(msg.Data) > 0 {
		message["data"] = msg.Data
	}
	if msg.Badge != nil {
		message["android"] = map[string]any{
			"notification": map[string]any{
				"notification_count": *msg.Badge,
			},
		}
	}
	return json.Marshal(map[string]any{"message": message})
}

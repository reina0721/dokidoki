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
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sideshow/apns2"
	"github.com/sideshow/apns2/token"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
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
	ErrSubscriptionGone      = errors.New("web push subscription expired or gone")
	ErrDeliveryFailed        = errors.New("push notification delivery failed")
)

type Adapter struct {
	settings   Settings
	http       *http.Client
	clock      clock.Source
	gate       dependency.Gate
	apnsClient *apns2.Client
	fcmKey     *rsa.PrivateKey

	tokenMu     sync.Mutex
	fcmToken    string
	fcmTokenExp time.Time
}

func New(s Settings, httpClient *http.Client, clk clock.Source) *Adapter {
	a := &Adapter{
		settings: s,
		http:     httpClient,
		clock:    clk,
	}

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
			a.apnsClient = client
		}
	}

	if s.FCMProjectID != "" && s.FCMClientEmail != "" && s.FCMPrivateKeyPEM != "" {
		if key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(s.FCMPrivateKeyPEM)); err == nil && key != nil {
			a.fcmKey = key
		}
	}

	return a
}

func (a *Adapter) WithGate(gate dependency.Gate) *Adapter {
	a.gate = gate
	return a
}

func (a *Adapter) VAPIDPublicKey() string {
	return a.settings.VAPIDPublicKey
}

func (a *Adapter) Channels() push.ChannelStatus {
	return push.ChannelStatus{
		WebPush: a.settings.VAPIDPublicKey != "" && a.settings.VAPIDPrivateKey != "",
		APNs:    a.apnsClient != nil && a.settings.APNsBundleID != "",
		FCM:     a.fcmKey != nil && a.settings.FCMProjectID != "" && a.settings.FCMClientEmail != "",
	}
}

func (a *Adapter) SendWeb(ctx context.Context, sub push.WebSubscription, msg push.WebMessage) (opErr error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !a.Channels().WebPush {
		return ErrChannelNotConfigured
	}
	if a.http == nil {
		return ErrHTTPClientUnavailable
	}
	endpoint := strings.TrimSpace(sub.Endpoint)
	if !validHTTPURL(endpoint) || strings.TrimSpace(sub.P256dh) == "" || strings.TrimSpace(sub.Auth) == "" {
		return ErrInvalidSubscription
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

	subscriber := normalizeVAPIDSubscriber(a.settings.VAPIDSubject)
	opts := &webpush.Options{
		HTTPClient:      a.http,
		Subscriber:      subscriber,
		Topic:           strings.TrimSpace(msg.Tag),
		TTL:             defaultWebPushTTL,
		Urgency:         webpush.UrgencyNormal,
		VAPIDPublicKey:  a.settings.VAPIDPublicKey,
		VAPIDPrivateKey: a.settings.VAPIDPrivateKey,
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
		finish(opErr != nil && !errors.Is(opErr, ErrChannelNotConfigured) && !errors.Is(opErr, ErrUnsupportedPlatform) && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	switch strings.ToLower(strings.TrimSpace(msg.Platform)) {
	case "ios":
		return a.sendAPNs(gatedCtx, msg)
	case "android":
		return a.sendFCM(gatedCtx, msg)
	default:
		return ErrUnsupportedPlatform
	}
}

func (a *Adapter) sendAPNs(ctx context.Context, msg push.DeviceMessage) error {
	if !a.Channels().APNs {
		return ErrChannelNotConfigured
	}

	payload, err := buildAPNsPayload(msg)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}

	notification := &apns2.Notification{
		DeviceToken: strings.TrimSpace(msg.Token),
		Topic:       a.settings.APNsBundleID,
		PushType:    apns2.PushTypeAlert,
		Priority:    apns2.PriorityHigh,
		Payload:     payload,
	}

	resp, err := a.apnsClient.PushWithContext(ctx, notification)
	if err != nil {
		return transport.HTTPFailure(err, fmt.Errorf("%w: %v", ErrDeliveryFailed, err))
	}
	if !resp.Sent() {
		return fmt.Errorf("%w: apns status %d (%s)", ErrDeliveryFailed, resp.StatusCode, resp.Reason)
	}
	return nil
}

func (a *Adapter) sendFCM(ctx context.Context, msg push.DeviceMessage) error {
	if !a.Channels().FCM {
		return ErrChannelNotConfigured
	}
	if a.http == nil {
		return ErrHTTPClientUnavailable
	}

	bearer, err := a.fcmAccessToken(ctx)
	if err != nil {
		return err
	}

	body, err := buildFCMPayload(msg)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}

	endpoint := fmt.Sprintf("%s/v1/projects/%s/messages:send", a.settings.FCMAPIBase, url.PathEscape(a.settings.FCMProjectID))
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
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close() // FCM delivery response body has been drained; close error cannot alter send outcome.
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: fcm status %d", ErrDeliveryFailed, resp.StatusCode)
	}
	return nil
}

func (a *Adapter) fcmAccessToken(ctx context.Context) (string, error) {
	now := clock.Now(a.clock)

	a.tokenMu.Lock()
	if a.fcmToken != "" && now.Add(tokenExpirySkew).Before(a.fcmTokenExp) {
		tok := a.fcmToken
		a.tokenMu.Unlock()
		return tok, nil
	}
	a.tokenMu.Unlock()

	assertion, err := a.signFCMAssertion(now)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDeliveryFailed, err)
	}

	form := url.Values{}
	form.Set("grant_type", fcmGrantType)
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.settings.FCMTokenURL, strings.NewReader(form.Encode()))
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
	a.tokenMu.Unlock()

	return parsed.AccessToken, nil
}

func (a *Adapter) signFCMAssertion(now time.Time) (string, error) {
	claims := jwt.MapClaims{
		"iss":   a.settings.FCMClientEmail,
		"sub":   a.settings.FCMClientEmail,
		"aud":   a.settings.FCMTokenURL,
		"scope": fcmMessagingScope,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	return tok.SignedString(a.fcmKey)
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

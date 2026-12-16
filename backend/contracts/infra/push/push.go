// Package push defines vendor-neutral contracts for browser Web Push (VAPID)
// and native device push notification (APNs / FCM) delivery adapters.
package push

import (
	"context"
	"errors"
)

// ErrSubscriptionGone indicates that the target browser subscription or device token
// has permanently expired or been unregistered upstream (HTTP 404 / 410 / Unregistered)
// and should be pruned by the caller.
var ErrSubscriptionGone = errors.New("push subscription expired or unregistered")

// WebSubscription holds a browser PushSubscription endpoint and encryption keys.
type WebSubscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// WebMessage carries a browser push payload.
type WebMessage struct {
	Title string            `json:"title"`
	Body  string            `json:"body"`
	URL   string            `json:"url,omitempty"`
	Icon  string            `json:"icon,omitempty"`
	Tag   string            `json:"tag,omitempty"`
	Data  map[string]string `json:"data,omitempty"`
}

// DeviceMessage carries a native push payload for iOS, Android, or Desktop devices.
type DeviceMessage struct {
	Platform string            `json:"platform"` // "ios", "android", or "desktop"
	Token    string            `json:"token"`
	Title    string            `json:"title"`
	Body     string            `json:"body"`
	Badge    *int              `json:"badge,omitempty"`
	Data     map[string]string `json:"data,omitempty"`
}

// ChannelStatus reports which external push transports are configured.
type ChannelStatus struct {
	WebPush bool
	APNs    bool
	FCM     bool
}

// Sender delivers push notifications via configured browser and mobile channels ("push.sender@1").
type Sender interface {
	VAPIDPublicKey() string
	Channels() ChannelStatus
	SendWeb(ctx context.Context, sub WebSubscription, msg WebMessage) error
	SendDevice(ctx context.Context, msg DeviceMessage) error
}

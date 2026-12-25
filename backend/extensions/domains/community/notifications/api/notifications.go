// Package api defines the public domain types, sentinel errors, persistence
// contract, and narrow cross-leaf notification inbox port for domains.notifications.
package api

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
)

const (
	// Notification categories.
	CategoryReply        = "reply"
	CategoryMention      = "mention"
	CategoryInteraction  = "interaction"
	CategoryFollow       = "follow"
	CategorySubscription = "subscription"
	CategorySystem       = "system"

	// Social and subscription event types.
	EventCommentReply     = "comment_reply"
	EventMention          = "mention"
	EventQuestionInvite   = "question_invite"
	EventLike             = "like"
	EventCoin             = "coin"
	EventFavorite         = "favorite"
	EventRepost           = "repost"
	EventNewFollower      = "new_follower"
	EventSpecialPublish   = "special_publish"
	EventLiveStart        = "live_start"
	EventQuestionAnswer   = "question_answer"
	EventCollectionUpdate = "collection_update"
	EventAnthologyUpdate  = "anthology_update"
	EventSeriesUpdate     = "series_update"

	// Durable critical system notice event types.
	EventReviewResult  = "review_result"
	EventBadgeGrant    = "badge_grant"
	EventSecurityAlert = "security_alert"
	EventReportReceipt = "report_receipt"
	EventPenalty       = "penalty"
	EventAppealResult  = "appeal_result"
	EventSystemNotice  = "system_notice"

	// Cross-domain lifecycle system event types.
	EventBountySettled = "bounty_settled"
	EventWikiProposal  = "wiki_proposal"
	EventBrandDeal     = "brand_deal"
	EventSponsorship   = "sponsorship"
	EventCommerceOrder = "commerce_order"

	// Delivery priority tiers.
	PriorityNormal   = "normal"
	PriorityCritical = "critical"

	// Digest schedule frequencies.
	DigestOff    = "off"
	DigestDaily  = "daily"
	DigestWeekly = "weekly"

	// Native / desktop push platforms.
	PlatformIOS     = "ios"
	PlatformAndroid = "android"
	PlatformDesktop = "desktop"

	// Job queue kinds and schedule identifiers.
	JobKindFanout        = "notifications.fanout"
	JobKindEmailDigest   = "notifications.email-digest"
	ScheduleIDDigestCron = "notifications.email-digest-schedule"
)

var (
	ErrNotFound            = errors.New("notification not found")
	ErrInvalidCategory     = errors.New("invalid notification category")
	ErrInvalidEventType    = errors.New("invalid notification event type")
	ErrInvalidSettings     = errors.New("invalid notification settings")
	ErrSystemInAppRequired = errors.New("system in-app notifications cannot be disabled")
	ErrInvalidSubscription = errors.New("invalid push subscription")
	ErrInvalidPlatform     = errors.New("invalid push device platform")
	ErrClosed              = errors.New("notification delivery buffer closed")
	ErrUnavailable         = errors.New("notification service unavailable")
)

// AllCategories returns the canonical ordered list of notification categories.
func AllCategories() []string {
	return []string{
		CategoryReply,
		CategoryMention,
		CategoryInteraction,
		CategoryFollow,
		CategorySubscription,
		CategorySystem,
	}
}

// ValidCategory reports whether c is one of the six supported notification categories.
func ValidCategory(c string) bool {
	switch c {
	case CategoryReply, CategoryMention, CategoryInteraction, CategoryFollow, CategorySubscription, CategorySystem:
		return true
	default:
		return false
	}
}

// ValidDevicePlatform reports whether p is a supported native/desktop push platform.
func ValidDevicePlatform(p string) bool {
	switch p {
	case PlatformIOS, PlatformAndroid, PlatformDesktop:
		return true
	default:
		return false
	}
}

// CategoryForEvent resolves the canonical category for a known event type.
func CategoryForEvent(eventType string) (string, bool) {
	switch eventType {
	case EventCommentReply:
		return CategoryReply, true
	case EventMention, EventQuestionInvite:
		return CategoryMention, true
	case EventLike, EventCoin, EventFavorite, EventRepost:
		return CategoryInteraction, true
	case EventNewFollower:
		return CategoryFollow, true
	case EventSpecialPublish, EventLiveStart, EventQuestionAnswer, EventCollectionUpdate, EventAnthologyUpdate, EventSeriesUpdate:
		return CategorySubscription, true
	case EventReviewResult, EventBadgeGrant, EventSecurityAlert, EventReportReceipt, EventPenalty, EventAppealResult, EventSystemNotice,
		EventBountySettled, EventWikiProposal, EventBrandDeal, EventSponsorship, EventCommerceOrder:
		return CategorySystem, true
	default:
		return "", false
	}
}

// IsFoldableEvent reports whether eventType collapses within the interaction folding window.
func IsFoldableEvent(eventType string) bool {
	switch eventType {
	case EventLike, EventCoin, EventFavorite, EventRepost:
		return true
	default:
		return false
	}
}

// IsSystemEvent reports whether eventType belongs to durable system notifications.
func IsSystemEvent(eventType string) bool {
	switch eventType {
	case EventReviewResult, EventBadgeGrant, EventSecurityAlert, EventReportReceipt, EventPenalty, EventAppealResult, EventSystemNotice:
		return true
	default:
		return false
	}
}

// IsFanoutEvent reports whether eventType is valid for asynchronous subscription fanout.
func IsFanoutEvent(eventType string) bool {
	switch eventType {
	case EventSpecialPublish, EventLiveStart, EventQuestionAnswer, EventCollectionUpdate, EventAnthologyUpdate, EventSeriesUpdate:
		return true
	default:
		return false
	}
}

// NoticeEvent is the unnamed struct alias exported on notifications.inbox@1 so
// sibling domains emit notifications without importing notifications/api.
type NoticeEvent = domain.NoticeEvent

// FanoutEvent is the unnamed struct alias exported on notifications.inbox@1 for
// asynchronous subscription fanout across special followers or explicit subscribers.
type FanoutEvent = domain.FanoutEvent

// Inbox is the narrow cross-leaf port provided as "notifications.inbox@1".
type Inbox interface {
	Notify(ctx context.Context, ev NoticeEvent) error
	EnqueueFanout(ctx context.Context, ev FanoutEvent) error
}

// Notification represents one persisted (possibly folded) user inbox record.
type Notification struct {
	NotificationID     string
	RecipientAccountID string
	Category           string
	EventType          string
	ActorAccountID     string
	ActorUID           int64
	RecentActorIDs     []string
	ActorCount         int64
	TargetKind         string
	TargetID           string
	Title              string
	Summary            string
	LinkPath           string
	Priority           string
	ReadAt             int64
	FoldWindowEnd      int64
	BroadcastID        string
	CreatedAt          int64
	UpdatedAt          int64
}

// UpsertNotificationInput carries normalized persistence fields for one notification delivery.
type UpsertNotificationInput struct {
	RecipientAccountID string
	Category           string
	EventType          string
	ActorAccountID     string
	ActorUID           int64
	TargetKind         string
	TargetID           string
	Title              string
	Summary            string
	LinkPath           string
	Priority           string
	BroadcastID        string
	Foldable           bool
	FoldWindowMillis   int64
	MaxRecentActors    int
	Now                int64
}

// PersistOutcome captures the stored notification, whether it folded into an
// existing unread row, and the recipient's updated unread counters.
type PersistOutcome struct {
	Notification Notification
	Folded       bool
	Counts       UnreadCounts
}

// UnreadCounts holds the recipient's atomic total and per-category unread counts.
type UnreadCounts struct {
	Total      int64
	ByCategory map[string]int64
}

// EmptyUnreadCounts returns zero-initialized unread counters across all six categories.
func EmptyUnreadCounts() UnreadCounts {
	byCat := make(map[string]int64, 6)
	for _, c := range AllCategories() {
		byCat[c] = 0
	}
	return UnreadCounts{
		Total:      0,
		ByCategory: byCat,
	}
}

// ListQuery specifies cursor-paginated inbox retrieval parameters.
type ListQuery struct {
	RecipientAccountID string
	Category           string
	UnreadOnly         bool
	HasCursor          bool
	CursorUpdatedAt    int64
	CursorID           string
	Limit              int
}

// ChannelPrefs configures delivery across all five channels for a single notification category.
type ChannelPrefs struct {
	InApp       bool
	Realtime    bool
	WebPush     bool
	MobilePush  bool
	EmailDigest bool
}

// NotificationSettings holds a user's Type x Channel matrix, email digest schedule,
// and local-timezone Do-Not-Disturb quiet hours.
type NotificationSettings struct {
	AccountID       string
	Matrix          map[string]ChannelPrefs
	DigestFrequency string // "off", "daily", "weekly"
	DigestLocalHour int    // 0..23
	DNDEnabled      bool
	DNDStartHour    int // 0..23
	DNDEndHour      int // 0..23
	UpdatedAt       int64
}

// DefaultSettings returns the canonical default preference matrix, digest schedule, and DND rules.
func DefaultSettings(accountID string) NotificationSettings {
	return NotificationSettings{
		AccountID: accountID,
		Matrix: map[string]ChannelPrefs{
			CategoryReply:        {InApp: true, Realtime: true, WebPush: true, MobilePush: true, EmailDigest: true},
			CategoryMention:      {InApp: true, Realtime: true, WebPush: true, MobilePush: true, EmailDigest: true},
			CategoryInteraction:  {InApp: true, Realtime: true, WebPush: false, MobilePush: false, EmailDigest: false},
			CategoryFollow:       {InApp: true, Realtime: true, WebPush: false, MobilePush: false, EmailDigest: true},
			CategorySubscription: {InApp: true, Realtime: true, WebPush: true, MobilePush: true, EmailDigest: true},
			CategorySystem:       {InApp: true, Realtime: true, WebPush: true, MobilePush: true, EmailDigest: true},
		},
		DigestFrequency: DigestDaily,
		DigestLocalHour: 9,
		DNDEnabled:      false,
		DNDStartHour:    23,
		DNDEndHour:      7,
	}
}

// NormalizeSettings fills missing categories with defaults and guarantees system.InApp stays true.
func NormalizeSettings(s NotificationSettings) NotificationSettings {
	def := DefaultSettings(s.AccountID)
	out := NotificationSettings{
		AccountID:       s.AccountID,
		Matrix:          make(map[string]ChannelPrefs, 6),
		DigestFrequency: s.DigestFrequency,
		DigestLocalHour: s.DigestLocalHour,
		DNDEnabled:      s.DNDEnabled,
		DNDStartHour:    s.DNDStartHour,
		DNDEndHour:      s.DNDEndHour,
		UpdatedAt:       s.UpdatedAt,
	}
	for _, cat := range AllCategories() {
		if ch, ok := s.Matrix[cat]; ok {
			out.Matrix[cat] = ch
		} else {
			out.Matrix[cat] = def.Matrix[cat]
		}
	}
	sys := out.Matrix[CategorySystem]
	sys.InApp = true
	out.Matrix[CategorySystem] = sys

	switch out.DigestFrequency {
	case DigestOff, DigestDaily, DigestWeekly:
	default:
		out.DigestFrequency = def.DigestFrequency
	}
	if out.DigestLocalHour < 0 || out.DigestLocalHour > 23 {
		out.DigestLocalHour = def.DigestLocalHour
	}
	if out.DNDStartHour < 0 || out.DNDStartHour > 23 {
		out.DNDStartHour = def.DNDStartHour
	}
	if out.DNDEndHour < 0 || out.DNDEndHour > 23 {
		out.DNDEndHour = def.DNDEndHour
	}
	return out
}

// WebPushSubscription represents a browser PushSubscription owned by one account.
type WebPushSubscription struct {
	SubscriptionID string
	AccountID      string
	Endpoint       string
	P256dh         string
	Auth           string
	UserAgent      string
	CreatedAt      int64
	UpdatedAt      int64
}

// DevicePushToken represents a mobile iOS (APNs) or Android (FCM) push token.
type DevicePushToken struct {
	DeviceID   string
	AccountID  string
	Platform   string // "ios" | "android"
	Token      string
	DeviceName string
	CreatedAt  int64
	UpdatedAt  int64
}

// DigestState tracks the last delivered email digest checkpoint per account.
type DigestState struct {
	AccountID           string
	LastDigestAt        int64
	LastDigestLocalDate string
	LastDigestCount     int
	UpdatedAt           int64
}

// RenderedDigest holds a formatted localized email digest payload.
type RenderedDigest struct {
	Locale  string
	Subject string
	Text    string
	HTML    string
}

// DigestPreview holds a rendered localized email digest preview without mutating delivery state.
type DigestPreview struct {
	Locale      string
	Timezone    string
	Subject     string
	Text        string
	HTML        string
	UnreadCount int
	Items       []Notification
}

// DigestRunStats summarizes one hourly digest sweep.
type DigestRunStats struct {
	Scanned int
	Sent    int
	Skipped int
	Failed  int
}

// SystemNoticeInput defines an administrative system notice send request.
type SystemNoticeInput struct {
	EventType           string
	Title               string
	Summary             string
	LinkPath            string
	TargetKind          string
	TargetID            string
	RecipientAccountIDs []string
	Broadcast           bool
	ActorAccountID      string
	ActorUID            int64
}

// SystemNoticeOutcome reports how many system notices were delivered or enqueued.
type SystemNoticeOutcome struct {
	BroadcastID string
	Delivered   int
	Broadcast   bool
}

// SystemBroadcast records an administrative system notice or site-wide broadcast dispatch for audit and recall.
type SystemBroadcast struct {
	BroadcastID      string
	EventType        string
	Title            string
	Summary          string
	LinkPath         string
	TargetKind       string
	TargetID         string
	Broadcast        bool
	RecipientCount   int
	Delivered        int
	ActorAccountID   string
	ActorUID         int64
	CreatedAt        int64
	RecalledAt       int64
	RecalledBy       string
	RecalledCount    int64
}

// ExportBundle aggregates all notification data belonging to one account for GDPR/data export.
type ExportBundle struct {
	Notifications        []Notification
	Settings             NotificationSettings
	WebPushSubscriptions []WebPushSubscription
	DevicePushTokens     []DevicePushToken
	DigestState          *DigestState
}

// Dispatcher is the leaf-internal engine capability consumed by HTTP and worker units.
type Dispatcher interface {
	Inbox
	DeliverImmediate(ctx context.Context, ev NoticeEvent) (PersistOutcome, bool, error)
	SendSystemNotice(ctx context.Context, in SystemNoticeInput) (SystemNoticeOutcome, error)
	ProcessFanout(ctx context.Context, ev FanoutEvent, heartbeat func(ctx context.Context, pct int, stage string) error) (int, error)
	RunHourlyDigest(ctx context.Context) (DigestRunStats, error)
	PreviewDigest(ctx context.Context, accountID, overrideLocale, overrideTimezone string, includeAllUnread bool, limit int) (DigestPreview, error)
}

// Store is the persistence contract owned by domains.notifications.
type Store interface {
	UpsertNotification(ctx context.Context, in UpsertNotificationInput) (PersistOutcome, error)
	ListNotifications(ctx context.Context, q ListQuery) ([]Notification, bool, error)
	GetUnreadCounts(ctx context.Context, accountID string) (UnreadCounts, error)
	MarkRead(ctx context.Context, accountID, notificationID string, now int64) (Notification, UnreadCounts, error)
	MarkAllRead(ctx context.Context, accountID, category string, now int64) (int64, UnreadCounts, error)
	DeleteNotification(ctx context.Context, accountID, notificationID string, now int64) (UnreadCounts, error)

	GetSettings(ctx context.Context, accountID string) (NotificationSettings, error)
	PutSettings(ctx context.Context, settings NotificationSettings, now int64) (NotificationSettings, error)
	ListDigestEnabledSettings(ctx context.Context, afterAccountID string, limit int) ([]NotificationSettings, error)
	ListKnownAccountIDs(ctx context.Context, afterAccountID string, limit int) ([]string, error)

	UpsertWebPushSubscription(ctx context.Context, sub WebPushSubscription, now int64) (WebPushSubscription, error)
	ListWebPushSubscriptions(ctx context.Context, accountID string) ([]WebPushSubscription, error)
	DeleteWebPushSubscription(ctx context.Context, accountID, subscriptionID, endpoint string) (bool, error)

	UpsertDevicePushToken(ctx context.Context, dev DevicePushToken, now int64) (DevicePushToken, error)
	ListDevicePushTokens(ctx context.Context, accountID string) ([]DevicePushToken, error)
	DeleteDevicePushToken(ctx context.Context, accountID, deviceID, token string) (bool, error)

	GetDigestState(ctx context.Context, accountID string) (DigestState, bool, error)
	SaveDigestState(ctx context.Context, state DigestState) error
	ListUnreadForDigest(ctx context.Context, accountID string, sinceMillis int64, categories []string, limit int) ([]Notification, error)

	SaveSystemBroadcast(ctx context.Context, rec SystemBroadcast) (SystemBroadcast, error)
	ListSystemBroadcasts(ctx context.Context, page, pageSize int) ([]SystemBroadcast, int64, error)
	RecallSystemBroadcast(ctx context.Context, broadcastID, actorAccountID string, now int64) (SystemBroadcast, error)

	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

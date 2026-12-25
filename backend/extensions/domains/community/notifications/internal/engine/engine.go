package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/config"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	defaultSocialBufferSize = 2048
	defaultPushBufferSize   = 2048
	deliveryDrainTimeout    = 10 * time.Second
	pushDispatchTimeout     = 8 * time.Second
	digestScanBatchSize     = 200
)

type pushTask struct {
	accountID  string
	webPush    bool
	mobilePush bool
	notif      api.Notification
	unread     int64
}

// Options configures a DeliveryEngine instance.
type Options struct {
	Store            api.Store
	RuntimeCfg       runtimecfg.Reader
	Blocking         BlockingRelations
	Privacy          InteractionPrivacyReader
	Preferences      ProfilePreferences
	Following        Following
	Mutual           MutualChecker
	SpecialFollowers SpecialFollowers
	Accounts         AccountDirectory
	Realtime         realtime.Publisher
	Push             push.Sender
	Mailer           MailDelivery
	DigestRenderer   DigestRenderer
	Jobs             jobs.Enqueuer
	Clock            clock.Source
	Logger           *slog.Logger
	AsyncBufferSize  int
}

// DeliveryEngine orchestrates omnichannel notification intake, filtering, folding,
// async buffered social persistence with clean Quiesce drain, realtime frames,
// Web Push/APNs/FCM dispatch, subscription fanout, and localized email digests.
type DeliveryEngine struct {
	store            api.Store
	runtimeCfg       runtimecfg.Reader
	blocking         BlockingRelations
	privacy          InteractionPrivacyReader
	preferences      ProfilePreferences
	following        Following
	mutual           MutualChecker
	specialFollowers SpecialFollowers
	accounts         AccountDirectory
	realtime         realtime.Publisher
	push             push.Sender
	mailer           MailDelivery
	digestRenderer   DigestRenderer
	jobs             jobs.Enqueuer
	clock            clock.Source
	logger           *slog.Logger

	lifeMu      sync.RWMutex
	active      bool
	closed      bool
	socialQueue chan api.NoticeEvent
	pushQueue   chan pushTask
	socialStop  chan struct{}
	socialDone  chan struct{}
	pushStop    chan struct{}
	pushDone    chan struct{}
}

// New constructs a DeliveryEngine with bounded async delivery queues.
func New(opts Options) *DeliveryEngine {
	bufSize := opts.AsyncBufferSize
	if bufSize <= 0 {
		bufSize = defaultSocialBufferSize
	}
	pushBuf := bufSize
	if pushBuf < 64 {
		pushBuf = defaultPushBufferSize
	}
	return &DeliveryEngine{
		store:            opts.Store,
		runtimeCfg:       opts.RuntimeCfg,
		blocking:         opts.Blocking,
		privacy:          opts.Privacy,
		preferences:      opts.Preferences,
		following:        opts.Following,
		mutual:           opts.Mutual,
		specialFollowers: opts.SpecialFollowers,
		accounts:         opts.Accounts,
		realtime:         opts.Realtime,
		push:             opts.Push,
		mailer:           opts.Mailer,
		digestRenderer:   opts.DigestRenderer,
		jobs:             opts.Jobs,
		clock:            opts.Clock,
		logger:           opts.Logger,
		socialQueue:      make(chan api.NoticeEvent, bufSize),
		pushQueue:        make(chan pushTask, pushBuf),
		socialStop:       make(chan struct{}),
		socialDone:       make(chan struct{}),
		pushStop:         make(chan struct{}),
		pushDone:         make(chan struct{}),
	}
}

// Unit returns the supervised host.Unit driving the async social notification worker
// and external push dispatcher with zero-drop Quiesce draining.
func (e *DeliveryEngine) Unit(id string) host.Unit {
	return host.Unit{
		ID:      id,
		Start:   e.start,
		Quiesce: e.quiesce,
	}
}

func (e *DeliveryEngine) start(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
	e.lifeMu.Lock()
	if e.active || e.closed {
		e.lifeMu.Unlock()
		return api.ErrClosed
	}
	if err := tasks.Go("notifications-social-drain", true, e.runSocialWorker); err != nil {
		e.lifeMu.Unlock()
		return err
	}
	if err := tasks.Go("notifications-push-drain", true, e.runPushWorker); err != nil {
		close(e.socialStop)
		e.closed = true
		e.lifeMu.Unlock()
		return err
	}
	e.active = true
	e.lifeMu.Unlock()
	return nil
}

// quiesce stops new async admission first, drains all buffered social events while
// persistence and realtime providers remain open, and then drains all queued external push tasks.
func (e *DeliveryEngine) quiesce(ctx context.Context) error {
	e.lifeMu.Lock()
	wasActive := e.active
	if !e.closed {
		e.closed = true
		close(e.socialStop)
	}
	e.lifeMu.Unlock()

	if !wasActive {
		return nil
	}

	select {
	case <-e.socialDone:
	case <-ctx.Done():
		return ctx.Err()
	}

	close(e.pushStop)
	select {
	case <-e.pushDone:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func (e *DeliveryEngine) runSocialWorker(ctx context.Context) error {
	defer close(e.socialDone)
	process := func(parentCtx context.Context, ev api.NoticeEvent) {
		runCtx := parentCtx
		if runCtx.Err() != nil {
			runCtx = context.Background()
		}
		writeCtx, cancel := context.WithTimeout(runCtx, deliveryDrainTimeout)
		defer cancel()
		if _, _, err := e.DeliverImmediate(writeCtx, ev); err != nil && e.logger != nil {
			e.logger.Warn("notifications async delivery failed", "eventType", ev.EventType, "error", err)
		}
	}

	drainAll := func() {
		for {
			select {
			case ev := <-e.socialQueue:
				process(context.Background(), ev)
			default:
				return
			}
		}
	}

	for {
		select {
		case ev := <-e.socialQueue:
			process(ctx, ev)
		case <-e.socialStop:
			drainAll()
			return nil
		case <-ctx.Done():
			drainAll()
			return nil
		}
	}
}

func (e *DeliveryEngine) runPushWorker(ctx context.Context) error {
	defer close(e.pushDone)
	process := func(parentCtx context.Context, task pushTask) {
		runCtx := parentCtx
		if runCtx.Err() != nil {
			runCtx = context.Background()
		}
		sendCtx, cancel := context.WithTimeout(runCtx, pushDispatchTimeout)
		defer cancel()
		e.dispatchPushNow(sendCtx, task)
	}

	drainAll := func() {
		for {
			select {
			case task := <-e.pushQueue:
				process(context.Background(), task)
			default:
				return
			}
		}
	}

	for {
		select {
		case task := <-e.pushQueue:
			process(ctx, task)
		case <-e.pushStop:
			drainAll()
			return nil
		case <-ctx.Done():
			drainAll()
			return nil
		}
	}
}

// Notify accepts one notification event via notifications.inbox@1.
// Critical/system notices persist synchronously; normal social events flow through the
// bounded async buffer (falling back to synchronous delivery if unstarted or under backpressure).
func (e *DeliveryEngine) Notify(ctx context.Context, raw api.NoticeEvent) error {
	if e == nil || e.store == nil {
		return api.ErrUnavailable
	}
	ev, err := NormalizeNoticeEvent(raw)
	if err != nil {
		return err
	}
	if ev.RecipientAccountID == "" {
		return nil
	}
	isCritical := ev.Priority == api.PriorityCritical || api.IsSystemEvent(ev.EventType)
	if isCritical {
		_, _, err := e.DeliverImmediate(ctx, ev)
		return err
	}
	if ev.ActorAccountID != "" && ev.ActorAccountID == ev.RecipientAccountID {
		return nil
	}

	e.lifeMu.RLock()
	if e.closed {
		e.lifeMu.RUnlock()
		return api.ErrClosed
	}
	if !e.active {
		e.lifeMu.RUnlock()
		_, _, err := e.DeliverImmediate(ctx, ev)
		return err
	}
	select {
	case e.socialQueue <- ev:
		e.lifeMu.RUnlock()
		return nil
	default:
		// Bounded backpressure: execute synchronously so no social event is silently dropped.
		e.lifeMu.RUnlock()
		_, _, err := e.DeliverImmediate(ctx, ev)
		return err
	}
}

// DeliverImmediate synchronously validates, filters, persists (or folds), publishes realtime
// frames, and schedules external Web Push / APNs / FCM delivery for one notification event.
// Returns (outcome, delivered, error). delivered is false when filtered by self/block/privacy/prefs.
func (e *DeliveryEngine) DeliverImmediate(ctx context.Context, raw api.NoticeEvent) (api.PersistOutcome, bool, error) {
	return e.deliverImmediateTagged(ctx, raw, "")
}

func (e *DeliveryEngine) deliverImmediateTagged(ctx context.Context, raw api.NoticeEvent, broadcastID string) (api.PersistOutcome, bool, error) {
	if e == nil || e.store == nil {
		return api.PersistOutcome{}, false, api.ErrUnavailable
	}
	ev, err := NormalizeNoticeEvent(raw)
	if err != nil {
		return api.PersistOutcome{}, false, err
	}
	if ev.RecipientAccountID == "" {
		return api.PersistOutcome{}, false, nil
	}

	isCritical := ev.Priority == api.PriorityCritical || api.IsSystemEvent(ev.EventType)
	if !isCritical {
		allowed, err := e.checkSocialAdmission(ctx, ev)
		if err != nil {
			return api.PersistOutcome{}, false, err
		}
		if !allowed {
			return api.PersistOutcome{}, false, nil
		}
	}

	settings, err := e.store.GetSettings(ctx, ev.RecipientAccountID)
	if err != nil {
		return api.PersistOutcome{}, false, err
	}
	settings = api.NormalizeSettings(settings)
	catPrefs := settings.Matrix[ev.Category]

	// Critical notices cannot be muted from in-app inbox persistence.
	if !isCritical && !catPrefs.InApp {
		return api.PersistOutcome{}, false, nil
	}

	cfg := config.Load(ctx, e.runtimeCfg)
	now := clock.Now(e.clock)
	outcome, err := e.store.UpsertNotification(ctx, api.UpsertNotificationInput{
		RecipientAccountID: ev.RecipientAccountID,
		Category:           ev.Category,
		EventType:          ev.EventType,
		ActorAccountID:     ev.ActorAccountID,
		ActorUID:           ev.ActorUID,
		TargetKind:         ev.TargetKind,
		TargetID:           ev.TargetID,
		Title:              ev.Title,
		Summary:            ev.Summary,
		LinkPath:           ev.LinkPath,
		Priority:           ev.Priority,
		BroadcastID:        broadcastID,
		Foldable:           api.IsFoldableEvent(ev.EventType) && ev.TargetID != "",
		FoldWindowMillis:   int64(cfg.FoldWindowSeconds) * 1000,
		MaxRecentActors:    cfg.FoldRecentActors,
		Now:                now.UnixMilli(),
	})
	if err != nil {
		return api.PersistOutcome{}, false, err
	}

	tz := e.resolveUserTimezone(ctx, ev.RecipientAccountID)
	inDND := !isCritical && IsInQuietHours(now, tz, settings)

	if !inDND && catPrefs.Realtime && e.realtime != nil {
		e.publishRealtime(ctx, outcome)
	}
	if !inDND && e.push != nil && (catPrefs.WebPush || catPrefs.MobilePush) {
		e.enqueuePush(ctx, pushTask{
			accountID:  ev.RecipientAccountID,
			webPush:    catPrefs.WebPush,
			mobilePush: catPrefs.MobilePush,
			notif:      outcome.Notification,
			unread:     outcome.Counts.Total,
		})
	}
	return outcome, true, nil
}

func (e *DeliveryEngine) checkSocialAdmission(ctx context.Context, ev api.NoticeEvent) (bool, error) {
	if ev.ActorAccountID != "" && ev.ActorAccountID == ev.RecipientAccountID {
		return false, nil
	}
	if ev.ActorAccountID != "" && e.blocking != nil {
		blocked, byOther, hidden, err := e.blocking.BlockRelations(ctx, ev.RecipientAccountID, ev.ActorAccountID, ev.ActorUID)
		if err != nil {
			return false, err
		}
		if blocked || byOther || hidden {
			return false, nil
		}
	}
	if ev.EventType == api.EventMention && ev.ActorAccountID != "" && e.privacy != nil {
		priv, err := e.privacy.InteractionPrivacy(ctx, ev.RecipientAccountID)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(priv.AllowMention)) {
		case "none", "nobody":
			return false, nil
		case "followers":
			if e.following == nil {
				return false, nil
			}
			ok, err := e.following.IsFollowing(ctx, ev.ActorAccountID, ev.RecipientAccountID)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		case "mutual":
			if e.mutual != nil {
				ok, err := e.mutual.IsMutual(ctx, ev.ActorAccountID, ev.RecipientAccountID)
				if err != nil {
					return false, err
				}
				if !ok {
					return false, nil
				}
			} else if e.following != nil {
				aToB, err := e.following.IsFollowing(ctx, ev.ActorAccountID, ev.RecipientAccountID)
				if err != nil {
					return false, err
				}
				if !aToB {
					return false, nil
				}
				bToA, err := e.following.IsFollowing(ctx, ev.RecipientAccountID, ev.ActorAccountID)
				if err != nil {
					return false, err
				}
				if !bToA {
					return false, nil
				}
			} else {
				return false, nil
			}
		}
	}
	return true, nil
}

func (e *DeliveryEngine) resolveUserLocaleTimezone(ctx context.Context, accountID string) (string, string) {
	locale := "en"
	tz := "UTC"
	if e.preferences != nil && accountID != "" {
		if prefs, found, err := e.preferences.PreferencesByAccountID(ctx, accountID); err == nil && found {
			if strings.TrimSpace(prefs.Locale) != "" {
				locale = strings.TrimSpace(prefs.Locale)
			}
			if strings.TrimSpace(prefs.Timezone) != "" {
				tz = strings.TrimSpace(prefs.Timezone)
			}
		}
	}
	return locale, tz
}

func (e *DeliveryEngine) resolveUserTimezone(ctx context.Context, accountID string) string {
	_, tz := e.resolveUserLocaleTimezone(ctx, accountID)
	return tz
}

func (e *DeliveryEngine) publishRealtime(ctx context.Context, outcome api.PersistOutcome) {
	n := outcome.Notification
	frame := map[string]any{
		"notificationId": n.NotificationID,
		"category":       n.Category,
		"eventType":      n.EventType,
		"title":          n.Title,
		"summary":        n.Summary,
		"linkPath":       n.LinkPath,
		"actorCount":     n.ActorCount,
		"folded":         outcome.Folded,
		"priority":       n.Priority,
		"unreadTotal":    outcome.Counts.Total,
		"unreadCategory": outcome.Counts.ByCategory[n.Category],
		"createdAt":      n.UpdatedAt,
	}
	payload, err := json.Marshal(frame)
	if err != nil {
		return
	}
	if err := realtime.PublishUser(ctx, e.realtime, n.RecipientAccountID, "notification.new", payload); err != nil && e.logger != nil {
		e.logger.Warn("notifications realtime publish failed", "accountId", n.RecipientAccountID, "error", err)
	}
}

func (e *DeliveryEngine) enqueuePush(ctx context.Context, task pushTask) {
	e.lifeMu.RLock()
	active := e.active
	e.lifeMu.RUnlock()

	if !active {
		e.dispatchPushNow(ctx, task)
		return
	}
	select {
	case e.pushQueue <- task:
	default:
		// Bounded backpressure: dispatch directly instead of dropping push delivery.
		e.dispatchPushNow(ctx, task)
	}
}

func (e *DeliveryEngine) dispatchPushNow(ctx context.Context, task pushTask) {
	if e.push == nil || e.store == nil {
		return
	}
	n := task.notif
	data := map[string]string{
		"notificationId": n.NotificationID,
		"category":       n.Category,
		"eventType":      n.EventType,
		"targetKind":     n.TargetKind,
		"targetId":       n.TargetID,
		"linkPath":       n.LinkPath,
	}
	badge := int(task.unread)

	if task.webPush {
		subs, err := e.store.ListWebPushSubscriptions(ctx, task.accountID)
		if err == nil {
			webMsg := push.WebMessage{
				Title: n.Title,
				Body:  n.Summary,
				URL:   n.LinkPath,
				Tag:   n.Category + ":" + n.TargetID,
				Data:  data,
			}
			for _, sub := range subs {
				if err := e.push.SendWeb(ctx, push.WebSubscription{
					Endpoint: sub.Endpoint,
					P256dh:   sub.P256dh,
					Auth:     sub.Auth,
				}, webMsg); err != nil {
					if errors.Is(err, push.ErrSubscriptionGone) {
						_, _ = e.store.DeleteWebPushSubscription(ctx, task.accountID, sub.SubscriptionID, sub.Endpoint)
					}
					if e.logger != nil {
						e.logger.Warn("notifications web push failed", "subscriptionId", sub.SubscriptionID, "error", err)
					}
				}
			}
		}
	}

	if task.mobilePush {
		tokens, err := e.store.ListDevicePushTokens(ctx, task.accountID)
		if err == nil {
			for _, dev := range tokens {
				if err := e.push.SendDevice(ctx, push.DeviceMessage{
					Platform: dev.Platform,
					Token:    dev.Token,
					Title:    n.Title,
					Body:     n.Summary,
					Badge:    &badge,
					Data:     data,
				}); err != nil {
					if errors.Is(err, push.ErrSubscriptionGone) {
						_, _ = e.store.DeleteDevicePushToken(ctx, task.accountID, dev.DeviceID, dev.Token)
					}
					if e.logger != nil {
						e.logger.Warn("notifications device push failed", "deviceId", dev.DeviceID, "platform", dev.Platform, "error", err)
					}
				}
			}
		}
	}
}

// EnqueueFanout submits an asynchronous subscription fanout job onto jobs.enqueuer@1 (QueueGeneral).
// If no durable job enqueuer is bound, it executes the bounded fanout synchronously.
func (e *DeliveryEngine) EnqueueFanout(ctx context.Context, ev api.FanoutEvent) error {
	if e == nil || e.store == nil {
		return api.ErrUnavailable
	}
	ev.EventType = strings.ToLower(strings.TrimSpace(ev.EventType))
	if !api.IsFanoutEvent(ev.EventType) {
		return api.ErrInvalidEventType
	}
	if e.jobs == nil {
		_, err := e.ProcessFanout(ctx, ev, nil)
		return err
	}

	body := map[string]any{
		"authorAccountId":       strings.TrimSpace(ev.AuthorAccountID),
		"authorUid":             ev.AuthorUID,
		"eventType":             ev.EventType,
		"targetKind":            strings.TrimSpace(ev.TargetKind),
		"targetId":              strings.TrimSpace(ev.TargetID),
		"title":                 strings.TrimSpace(ev.Title),
		"summary":               strings.TrimSpace(ev.Summary),
		"linkPath":              strings.TrimSpace(ev.LinkPath),
		"explicitSubscriberIds": ev.ExplicitSubscriberIDs,
		"useSpecialFollowers":   ev.UseSpecialFollowers,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	dedupeKey := "fanout:" + ev.EventType + ":" + hex.EncodeToString(sum[:12])
	_, err = e.jobs.Enqueue(ctx, jobs.Request{
		Queue:       jobs.QueueGeneral,
		Kind:        api.JobKindFanout,
		DedupeKey:   dedupeKey,
		Payload:     raw,
		RunAt:       clock.Now(e.clock),
		MaxAttempts: 5,
	})
	return err
}

// ProcessFanout expands special followers and/or explicit subscriber lists in bounded chunks
// and delivers subscription notifications to each unique non-self recipient.
func (e *DeliveryEngine) ProcessFanout(ctx context.Context, ev api.FanoutEvent, heartbeat func(ctx context.Context, pct int, stage string) error) (int, error) {
	if e == nil || e.store == nil {
		return 0, api.ErrUnavailable
	}
	ev.EventType = strings.ToLower(strings.TrimSpace(ev.EventType))
	if !api.IsFanoutEvent(ev.EventType) {
		return 0, api.ErrInvalidEventType
	}
	cfg := config.Load(ctx, e.runtimeCfg)
	chunkSize := cfg.FanoutChunkSize
	if chunkSize <= 0 {
		chunkSize = config.DefaultFanoutChunkSize
	}

	authorID := strings.TrimSpace(ev.AuthorAccountID)
	seen := make(map[string]struct{})
	delivered := 0

	deliverOne := func(recipientID string) error {
		recipientID = strings.TrimSpace(recipientID)
		if recipientID == "" || recipientID == authorID {
			return nil
		}
		if _, dup := seen[recipientID]; dup {
			return nil
		}
		seen[recipientID] = struct{}{}
		_, ok, err := e.DeliverImmediate(ctx, api.NoticeEvent{
			RecipientAccountID: recipientID,
			Category:           api.CategorySubscription,
			EventType:          ev.EventType,
			ActorAccountID:     authorID,
			ActorUID:           ev.AuthorUID,
			TargetKind:         ev.TargetKind,
			TargetID:           ev.TargetID,
			Title:              ev.Title,
			Summary:            ev.Summary,
			LinkPath:           ev.LinkPath,
			Priority:           api.PriorityNormal,
		})
		if err != nil {
			return err
		}
		if ok {
			delivered++
		}
		return nil
	}

	wantSpecial := ev.UseSpecialFollowers || ev.EventType == api.EventSpecialPublish || ev.EventType == api.EventLiveStart
	if wantSpecial && authorID != "" && e.specialFollowers != nil {
		cursor := ""
		chunkNum := 0
		for {
			if err := ctx.Err(); err != nil {
				return delivered, err
			}
			ids, err := e.specialFollowers.ListSpecialFollowerIDs(ctx, authorID, cursor, chunkSize)
			if err != nil {
				return delivered, err
			}
			if len(ids) == 0 {
				break
			}
			for _, id := range ids {
				if err := deliverOne(id); err != nil {
					return delivered, err
				}
			}
			chunkNum++
			if heartbeat != nil {
				// Heartbeat failure must not abort committed fanout chunk progress.
				_ = heartbeat(ctx, min(50, chunkNum*10), "special_followers_chunk_"+strconv.Itoa(chunkNum))
			}
			last := ids[len(ids)-1]
			if len(ids) < chunkSize || last == cursor {
				break
			}
			cursor = last
		}
	}

	totalExplicit := len(ev.ExplicitSubscriberIDs)
	for start := 0; start < totalExplicit; start += chunkSize {
		if err := ctx.Err(); err != nil {
			return delivered, err
		}
		end := min(start+chunkSize, totalExplicit)
		for _, id := range ev.ExplicitSubscriberIDs[start:end] {
			if err := deliverOne(id); err != nil {
				return delivered, err
			}
		}
		if heartbeat != nil && totalExplicit > 0 {
			pct := 50 + (end*50)/totalExplicit
			// Heartbeat failure must not abort committed fanout chunk progress.
			_ = heartbeat(ctx, min(99, pct), "explicit_subscribers")
		}
	}
	return delivered, nil
}

// SendSystemNotice synchronously delivers critical durable system notices to targeted accounts
// or broadcasts across all accounts known to the notifications store.
func (e *DeliveryEngine) SendSystemNotice(ctx context.Context, in api.SystemNoticeInput) (api.SystemNoticeOutcome, error) {
	if e == nil || e.store == nil {
		return api.SystemNoticeOutcome{}, api.ErrUnavailable
	}
	eventType := strings.ToLower(strings.TrimSpace(in.EventType))
	if eventType == "" {
		eventType = api.EventSystemNotice
	}
	if !api.IsSystemEvent(eventType) {
		return api.SystemNoticeOutcome{}, api.ErrInvalidEventType
	}

	nowMs := clock.Now(e.clock).UnixMilli()
	record, err := e.store.SaveSystemBroadcast(ctx, api.SystemBroadcast{
		EventType:      eventType,
		Title:          strings.TrimSpace(in.Title),
		Summary:        strings.TrimSpace(in.Summary),
		LinkPath:       strings.TrimSpace(in.LinkPath),
		TargetKind:     strings.TrimSpace(in.TargetKind),
		TargetID:       strings.TrimSpace(in.TargetID),
		Broadcast:      in.Broadcast,
		RecipientCount: len(in.RecipientAccountIDs),
		ActorAccountID: strings.TrimSpace(in.ActorAccountID),
		ActorUID:       in.ActorUID,
		CreatedAt:      nowMs,
	})
	if err != nil {
		return api.SystemNoticeOutcome{}, err
	}
	broadcastID := record.BroadcastID

	seen := make(map[string]struct{})
	delivered := 0
	sendTo := func(recipientID string) error {
		recipientID = strings.TrimSpace(recipientID)
		if recipientID == "" {
			return nil
		}
		if _, dup := seen[recipientID]; dup {
			return nil
		}
		seen[recipientID] = struct{}{}
		_, ok, err := e.deliverImmediateTagged(ctx, api.NoticeEvent{
			RecipientAccountID: recipientID,
			Category:           api.CategorySystem,
			EventType:          eventType,
			ActorAccountID:     strings.TrimSpace(in.ActorAccountID),
			ActorUID:           in.ActorUID,
			TargetKind:         strings.TrimSpace(in.TargetKind),
			TargetID:           strings.TrimSpace(in.TargetID),
			Title:              strings.TrimSpace(in.Title),
			Summary:            strings.TrimSpace(in.Summary),
			LinkPath:           strings.TrimSpace(in.LinkPath),
			Priority:           api.PriorityCritical,
		}, broadcastID)
		if err != nil {
			return err
		}
		if ok {
			delivered++
		}
		return nil
	}

	if !in.Broadcast {
		for _, id := range in.RecipientAccountIDs {
			if err := sendTo(id); err != nil {
				record.Delivered = delivered
				_, _ = e.store.SaveSystemBroadcast(ctx, record)
				return api.SystemNoticeOutcome{BroadcastID: broadcastID, Delivered: delivered, Broadcast: false}, err
			}
		}
		record.Delivered = delivered
		record.RecipientCount = len(seen)
		_, _ = e.store.SaveSystemBroadcast(ctx, record)
		return api.SystemNoticeOutcome{BroadcastID: broadcastID, Delivered: delivered, Broadcast: false}, nil
	}

	cfg := config.Load(ctx, e.runtimeCfg)
	chunkSize := cfg.FanoutChunkSize
	if chunkSize <= 0 {
		chunkSize = config.DefaultFanoutChunkSize
	}
	cursor := ""
	for {
		if err := ctx.Err(); err != nil {
			record.Delivered = delivered
			_, _ = e.store.SaveSystemBroadcast(ctx, record)
			return api.SystemNoticeOutcome{BroadcastID: broadcastID, Delivered: delivered, Broadcast: true}, err
		}
		ids, err := e.store.ListKnownAccountIDs(ctx, cursor, chunkSize)
		if err != nil {
			record.Delivered = delivered
			_, _ = e.store.SaveSystemBroadcast(ctx, record)
			return api.SystemNoticeOutcome{BroadcastID: broadcastID, Delivered: delivered, Broadcast: true}, err
		}
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			if err := sendTo(id); err != nil {
				record.Delivered = delivered
				_, _ = e.store.SaveSystemBroadcast(ctx, record)
				return api.SystemNoticeOutcome{BroadcastID: broadcastID, Delivered: delivered, Broadcast: true}, err
			}
		}
		last := ids[len(ids)-1]
		if len(ids) < chunkSize || last == cursor {
			break
		}
		cursor = last
	}
	record.Delivered = delivered
	record.RecipientCount = len(seen)
	_, _ = e.store.SaveSystemBroadcast(ctx, record)
	return api.SystemNoticeOutcome{BroadcastID: broadcastID, Delivered: delivered, Broadcast: true}, nil
}

// PreviewDigest renders a localized offline email digest preview for accountID without
// sending an email or advancing notification-digest-state.
func (e *DeliveryEngine) PreviewDigest(ctx context.Context, accountID, overrideLocale, overrideTimezone string, includeAllUnread bool, limit int) (api.DigestPreview, error) {
	if e == nil || e.store == nil {
		return api.DigestPreview{}, api.ErrUnavailable
	}
	cfg := config.Load(ctx, e.runtimeCfg)
	if limit <= 0 || limit > cfg.DigestMaxItems {
		limit = cfg.DigestMaxItems
	}

	settings, err := e.store.GetSettings(ctx, accountID)
	if err != nil {
		return api.DigestPreview{}, err
	}
	categories := DigestEnabledCategories(settings)
	var since int64
	if !includeAllUnread {
		if st, found, err := e.store.GetDigestState(ctx, accountID); err == nil && found {
			since = st.LastDigestAt
		}
	}
	items, err := e.store.ListUnreadForDigest(ctx, accountID, since, categories, limit)
	if err != nil {
		return api.DigestPreview{}, err
	}

	locale, tz := e.resolveUserLocaleTimezone(ctx, accountID)
	if strings.TrimSpace(overrideLocale) != "" {
		locale = strings.TrimSpace(overrideLocale)
	}
	if strings.TrimSpace(overrideTimezone) != "" {
		tz = strings.TrimSpace(overrideTimezone)
	}
	_, resolvedTZ := ResolveLocation(tz)

	rendered := e.renderDigest(locale, resolvedTZ, items)
	return api.DigestPreview{
		Locale:      rendered.Locale,
		Timezone:    resolvedTZ,
		Subject:     rendered.Subject,
		Text:        rendered.Text,
		HTML:        rendered.HTML,
		UnreadCount: len(items),
		Items:       items,
	}, nil
}

// RunHourlyDigest sweeps digest-enabled users and dispatches localized unread email digests
// strictly to recipients whose local timezone hour matches their configured digestLocalHour.
func (e *DeliveryEngine) RunHourlyDigest(ctx context.Context) (api.DigestRunStats, error) {
	if e == nil || e.store == nil {
		return api.DigestRunStats{}, api.ErrUnavailable
	}
	cfg := config.Load(ctx, e.runtimeCfg)
	now := clock.Now(e.clock)
	var stats api.DigestRunStats

	cursor := ""
	for {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		batch, err := e.store.ListDigestEnabledSettings(ctx, cursor, digestScanBatchSize)
		if err != nil {
			return stats, err
		}
		if len(batch) == 0 {
			break
		}
		for _, settings := range batch {
			stats.Scanned++
			locale, tz := e.resolveUserLocaleTimezone(ctx, settings.AccountID)
			state, _, err := e.store.GetDigestState(ctx, settings.AccountID)
			if err != nil {
				stats.Failed++
				continue
			}
			due, localDate := IsDigestDue(now, tz, settings, state)
			if !due {
				stats.Skipped++
				continue
			}
			categories := DigestEnabledCategories(settings)
			items, err := e.store.ListUnreadForDigest(ctx, settings.AccountID, state.LastDigestAt, categories, cfg.DigestMaxItems)
			if err != nil {
				stats.Failed++
				continue
			}
			if len(items) == 0 {
				stats.Skipped++
				continue
			}
			if e.mailer == nil || e.accounts == nil {
				stats.Skipped++
				continue
			}
			acct, found, err := e.accounts.ByAccountID(ctx, settings.AccountID)
			if err != nil || !found || strings.TrimSpace(acct.Email) == "" {
				stats.Skipped++
				continue
			}

			_, resolvedTZ := ResolveLocation(tz)
			rendered := e.renderDigest(locale, resolvedTZ, items)
			if _, err := e.mailer.Deliver(ctx, MailMessage{
				Recipient: strings.TrimSpace(acct.Email),
				Subject:   rendered.Subject,
				Text:      rendered.Text,
				HTML:      rendered.HTML,
			}); err != nil {
				stats.Failed++
				if e.logger != nil {
					e.logger.Warn("notifications digest mail failed", "accountId", settings.AccountID, "error", err)
				}
				continue
			}

			if err := e.store.SaveDigestState(ctx, api.DigestState{
				AccountID:           settings.AccountID,
				LastDigestAt:        now.UnixMilli(),
				LastDigestLocalDate: localDate,
				LastDigestCount:     len(items),
				UpdatedAt:           now.UnixMilli(),
			}); err != nil {
				stats.Failed++
				continue
			}
			stats.Sent++
		}
		last := batch[len(batch)-1].AccountID
		if len(batch) < digestScanBatchSize || last == cursor {
			break
		}
		cursor = last
	}
	return stats, nil
}

func (e *DeliveryEngine) renderDigest(locale, timezone string, items []api.Notification) api.RenderedDigest {
	if e.digestRenderer != nil {
		return e.digestRenderer.RenderDigest(locale, timezone, items)
	}
	return api.RenderedDigest{
		Locale: locale,
	}
}

package dispatcher

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/feeds"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/config"
)

const (
	// JobKindWebhookDeliver is the jobs.handlers@1 kind for outbound webhook delivery.
	JobKindWebhookDeliver = "openplatform.webhook-deliver"

	HeaderSignature256 = "X-DokiDoki-Signature-256"
	HeaderEvent        = "X-DokiDoki-Event"
	HeaderDelivery     = "X-DokiDoki-Delivery"

	signingSecretBytes = 32
)

// SupportedWebhookEvents returns the canonical list of subscribable webhook event names.
func SupportedWebhookEvents() []string {
	return []string{
		"video.published",
		"video.updated",
		"comment.created",
		"article.published",
		"moment.created",
		"circle.post.created",
		"circle.member.joined",
		"follower.created",
		"ping",
	}
}

// SignPayload computes the HMAC-SHA256 webhook signature header value ("sha256=<hex>").
func SignPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature validates signatureHeader against secret and body in constant time.
func VerifySignature(secret string, body []byte, signatureHeader string) bool {
	if secret == "" || !strings.HasPrefix(signatureHeader, "sha256=") {
		return false
	}
	expected := SignPayload(secret, body)
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

// GenerateSigningSecret creates a new random signing secret with prefix "whsec_".
func GenerateSigningSecret(rng io.Reader) (string, error) {
	if rng == nil {
		rng = rand.Reader
	}
	buf := make([]byte, signingSecretBytes)
	if _, err := io.ReadFull(rng, buf); err != nil {
		return "", err
	}
	return "whsec_" + base64.RawURLEncoding.EncodeToString(buf), nil
}

// BackoffDelay returns the exponential retry delay for failed attempt n (1-indexed):
// 10s -> 30s -> 120s -> 600s -> 1800s.
func BackoffDelay(failedAttempt int) time.Duration {
	switch failedAttempt {
	case 1:
		return 10 * time.Second
	case 2:
		return 30 * time.Second
	case 3:
		return 120 * time.Second
	case 4:
		return 600 * time.Second
	default:
		if failedAttempt < 1 {
			return 10 * time.Second
		}
		return 1800 * time.Second
	}
}

// ValidatePublicHTTPSURL enforces strict https:// public destination URLs before persistence.
func ValidatePublicHTTPSURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return api.ErrInvalidWebhookURL
	}
	if u.User != nil {
		return api.ErrInvalidWebhookURL
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") {
		return api.ErrInvalidWebhookURL
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		uip := ip.Unmap()
		if uip.IsLoopback() || uip.IsPrivate() || uip.IsLinkLocalUnicast() || uip.IsLinkLocalMulticast() || uip.IsMulticast() || uip.IsUnspecified() || !uip.IsGlobalUnicast() {
			return api.ErrInvalidWebhookURL
		}
		cgnat := netip.MustParsePrefix("100.64.0.0/10")
		if uip.Is4() && cgnat.Contains(uip) {
			return api.ErrInvalidWebhookURL
		}
	}
	return nil
}

// Options configures a Dispatcher service.
type Options struct {
	Circles            api.CircleAuthority
	Store              api.Store
	SyndicationSources *SyndicationRegistry
	Poster             api.HTTPPoster
	Jobs               jobs.Enqueuer
	RuntimeCfg         runtimecfg.Reader
	Clock              clock.Source
	Random             io.Reader
	Logger             *slog.Logger
	VideoCards         api.VideoCards
	ProfileCards       api.ProfileCards
}

// Service implements api.Dispatcher cleanly without net/http imports.
type Service struct {
	circles      api.CircleAuthority
	store        api.Store
	syndication  *SyndicationRegistry
	poster       api.HTTPPoster
	jobs         jobs.Enqueuer
	runtimeCfg   runtimecfg.Reader
	clk          clock.Source
	rng          io.Reader
	logger       *slog.Logger
	videoCards   api.VideoCards
	profileCards api.ProfileCards
}

// New constructs an openplatform Dispatcher service.
func New(opts Options) *Service {
	reg := opts.SyndicationSources
	if reg == nil {
		reg = NewSyndicationSources().Seal()
	}
	return &Service{
		circles:      opts.Circles,
		store:        opts.Store,
		syndication:  reg,
		poster:       opts.Poster,
		jobs:         opts.Jobs,
		runtimeCfg:   opts.RuntimeCfg,
		clk:          opts.Clock,
		rng:          opts.Random,
		logger:       opts.Logger,
		videoCards:   opts.VideoCards,
		profileCards: opts.ProfileCards,
	}
}

func (s *Service) now() time.Time {
	return clock.Now(s.clk).UTC()
}

func (s *Service) canDeliver(ctx context.Context, hook api.WebhookRecord) (bool, error) {
	if hook.OwnerType != api.OwnerCircle {
		return hook.OwnerType == api.OwnerCreator, nil
	}
	if s.circles == nil {
		return false, errors.New("circle authority unavailable")
	}
	active, admin, err := s.circles.CheckCircleAdmin(ctx, hook.OwnerID, hook.CreatorAccountID)
	return active && admin, err
}

func (s *Service) DispatchEvent(ctx context.Context, ownerType, ownerID, event string, payload []byte) ([]api.WebhookDelivery, error) {
	if s.store == nil {
		return nil, errors.New("openplatform store unavailable")
	}
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.WebhooksEnabled {
		return nil, nil
	}
	hooks, err := s.store.ListWebhooks(ctx, ownerType, ownerID)
	if err != nil {
		return nil, err
	}
	nowMs := s.now().UnixMilli()
	var created []api.WebhookDelivery
	for _, hook := range hooks {
		if !hook.Enabled || !slices.Contains(hook.Events, event) {
			continue
		}
		allowed, err := s.canDeliver(ctx, hook)
		if err != nil {
			return created, err
		}
		if !allowed {
			continue
		}
		del, err := s.enqueueDelivery(ctx, hook, event, payload, nowMs)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("openplatform webhook enqueue failed", "webhookId", hook.WebhookID, "error", err)
			}
			continue
		}
		created = append(created, del)
	}
	return created, nil
}

func (s *Service) TriggerPing(ctx context.Context, webhook api.WebhookRecord) (api.WebhookDelivery, error) {
	if s.store == nil {
		return api.WebhookDelivery{}, errors.New("openplatform store unavailable")
	}
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.WebhooksEnabled {
		return api.WebhookDelivery{}, api.ErrFeatureDisabled
	}
	now := s.now()
	payload, err := json.Marshal(map[string]any{
		"event":     "ping",
		"webhookId": webhook.WebhookID,
		"ownerType": webhook.OwnerType,
		"ownerId":   webhook.OwnerID,
		"timestamp": now.UnixMilli(),
	})
	if err != nil {
		return api.WebhookDelivery{}, err
	}
	return s.enqueueDelivery(ctx, webhook, "ping", payload, now.UnixMilli())
}

func (s *Service) enqueueDelivery(ctx context.Context, webhook api.WebhookRecord, event string, payload []byte, nowMs int64) (api.WebhookDelivery, error) {
	del, err := s.store.CreateDelivery(ctx, api.WebhookDelivery{
		WebhookID:   webhook.WebhookID,
		Event:       event,
		Payload:     payload,
		Status:      api.DeliveryStatusPending,
		Attempts:    0,
		OutcomeCode: "queued",
		CreatedAt:   nowMs,
		UpdatedAt:   nowMs,
	})
	if err != nil {
		return api.WebhookDelivery{}, err
	}
	if s.jobs != nil {
		jobPayload, marshalErr := json.Marshal(map[string]string{"deliveryId": del.DeliveryID})
		if marshalErr != nil {
			return del, marshalErr
		}
		_, enqErr := s.jobs.Enqueue(ctx, jobs.Request{
			Queue:       jobs.QueueGeneral,
			Kind:        JobKindWebhookDeliver,
			DedupeKey:   "openplatform:wh:" + del.DeliveryID + ":a1",
			Payload:     jobPayload,
			RunAt:       time.UnixMilli(nowMs).UTC(),
			MaxAttempts: 1,
		})
		if enqErr != nil && !errors.Is(enqErr, jobs.ErrDuplicateJob) {
			return del, enqErr
		}
		return del, nil
	}
	if s.poster != nil {
		if err := s.DeliverAttempt(ctx, del.DeliveryID); err != nil {
			return del, err
		}
		if refreshed, ok, err := s.store.GetDelivery(ctx, del.DeliveryID); err == nil && ok {
			return refreshed, nil
		}
	}
	return del, nil
}

// DeliverAttempt performs one signed outbound HTTP POST delivery attempt and schedules
// an exponential-backoff retry job if the attempt fails and retries remain.
func (s *Service) DeliverAttempt(ctx context.Context, deliveryID string) error {
	if s.store == nil || deliveryID == "" {
		return nil
	}
	del, found, err := s.store.GetDelivery(ctx, deliveryID)
	if err != nil || !found {
		return err
	}
	hook, hookFound, err := s.store.GetWebhook(ctx, del.WebhookID)
	if err != nil {
		return err
	}
	now := s.now()
	nowMs := now.UnixMilli()
	if !hookFound || !hook.Enabled {
		return s.store.UpdateDeliveryAttempt(ctx, del.DeliveryID, api.DeliveryStatusFailed, del.Attempts+1, 0, 0, "webhook_disabled", nil, nil, nowMs)
	}

	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.WebhooksEnabled {
		return s.store.UpdateDeliveryAttempt(ctx, del.DeliveryID, api.DeliveryStatusFailed, del.Attempts+1, 0, 0, "webhooks_disabled", nil, nil, nowMs)
	}

	allowed, err := s.canDeliver(ctx, hook)
	if err != nil {
		return err
	}
	if !allowed {
		return s.store.UpdateDeliveryAttempt(ctx, del.DeliveryID, api.DeliveryStatusFailed, del.Attempts+1, 0, 0, "webhook_forbidden", nil, nil, nowMs)
	}
	attempt := del.Attempts + 1
	timeout := time.Duration(cfg.WebhookTimeoutMs) * time.Millisecond
	sig := SignPayload(hook.SigningSecret, del.Payload)
	headers := map[string]string{
		"Content-Type":     "application/json; charset=utf-8",
		HeaderSignature256: sig,
		HeaderEvent:        del.Event,
		HeaderDelivery:     del.DeliveryID,
		"User-Agent":       "DokiDoki-Webhooks/1.0",
	}

	started := s.now()
	var statusCode int
	var postErr error
	if s.poster == nil {
		postErr = errors.New("outbound client unavailable")
	} else {
		statusCode, _, postErr = s.poster(ctx, hook.TargetURL, headers, del.Payload, timeout)
	}
	latencyMs := s.now().Sub(started).Milliseconds()
	if latencyMs < 0 {
		latencyMs = 0
	}

	if postErr == nil && statusCode >= 200 && statusCode < 300 {
		deliveredAt := s.now().UnixMilli()
		return s.store.UpdateDeliveryAttempt(ctx, del.DeliveryID, api.DeliveryStatusSucceeded, attempt, statusCode, latencyMs, "delivered", nil, &deliveredAt, deliveredAt)
	}

	outcome := classifyDeliveryOutcome(s.poster == nil, statusCode, postErr)
	finishedMs := s.now().UnixMilli()
	if attempt <= cfg.WebhookMaxRetries {
		delay := BackoffDelay(attempt)
		retryTime := time.UnixMilli(finishedMs).UTC().Add(delay)
		retryMs := retryTime.UnixMilli()
		if err := s.store.UpdateDeliveryAttempt(ctx, del.DeliveryID, api.DeliveryStatusRetrying, attempt, statusCode, latencyMs, outcome, &retryMs, nil, finishedMs); err != nil {
			return err
		}
		if s.jobs != nil {
			jobPayload, marshalErr := json.Marshal(map[string]string{"deliveryId": del.DeliveryID})
			if marshalErr == nil {
				_, _ = s.jobs.Enqueue(ctx, jobs.Request{
					Queue:       jobs.QueueGeneral,
					Kind:        JobKindWebhookDeliver,
					DedupeKey:   fmt.Sprintf("openplatform:wh:%s:a%d", del.DeliveryID, attempt+1),
					Payload:     jobPayload,
					RunAt:       retryTime,
					MaxAttempts: 1,
				})
			}
		}
		return nil
	}

	return s.store.UpdateDeliveryAttempt(ctx, del.DeliveryID, api.DeliveryStatusFailed, attempt, statusCode, latencyMs, outcome, nil, nil, finishedMs)
}

func classifyDeliveryOutcome(noClient bool, statusCode int, err error) string {
	if noClient {
		return "client_unavailable"
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "timeout"
		}
		return "transport_error"
	}
	switch {
	case statusCode >= 500:
		return "http_5xx"
	case statusCode >= 400:
		return "http_4xx"
	default:
		return "http_unexpected"
	}
}

// DecodeJobDeliveryID extracts deliveryId from a webhook-deliver job payload.
func DecodeJobDeliveryID(payload []byte) (string, error) {
	var body map[string]string
	if err := json.Unmarshal(payload, &body); err != nil {
		return "", err
	}
	id := strings.TrimSpace(body["deliveryId"])
	if id == "" {
		return "", errors.New("missing deliveryId in webhook job payload")
	}
	return id, nil
}

// --- Bot Slash Commands ---

func (s *Service) InvokeBotCommand(ctx context.Context, in api.InvokeBotCommandInput) (api.BotCommandInvocation, error) {
	if s.store == nil {
		return api.BotCommandInvocation{}, errors.New("openplatform store unavailable")
	}
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.BotsEnabled {
		return api.BotCommandInvocation{}, api.ErrFeatureDisabled
	}
	bot, found, err := s.store.GetBot(ctx, in.BotID)
	if err != nil {
		return api.BotCommandInvocation{}, err
	}
	if !found {
		return api.BotCommandInvocation{}, api.ErrNotFound
	}
	if !bot.Active {
		return api.BotCommandInvocation{}, api.ErrBotInactive
	}
	cmd := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(in.Command), "/"))
	if cmd == "" || !slices.Contains(bot.AllowedCommands, cmd) {
		return api.BotCommandInvocation{}, api.ErrUnsupportedCommand
	}

	started := s.now()
	nowMs := started.UnixMilli()
	status := "succeeded"
	statusCode := 200
	outputText := fmt.Sprintf("bot=%s command=%s status=ok", bot.Handle, cmd)

	if bot.CallbackURL != "" {
		bodyBytes, err := json.Marshal(map[string]any{
			"event":          "bot.command",
			"botId":          bot.BotID,
			"botHandle":      bot.Handle,
			"command":        cmd,
			"args":           in.Args,
			"contextType":    in.ContextType,
			"contextId":      in.ContextID,
			"actorAccountId": in.ActorAccountID,
			"actorUid":       in.ActorUID,
			"timestamp":      nowMs,
		})
		if err != nil {
			return api.BotCommandInvocation{}, err
		}
		headers := map[string]string{
			"Content-Type": "application/json; charset=utf-8",
			HeaderEvent:    "bot.command",
			"User-Agent":   "DokiDoki-Bots/1.0",
		}
		if bot.SigningSecret != "" {
			headers[HeaderSignature256] = SignPayload(bot.SigningSecret, bodyBytes)
		}
		if s.poster == nil {
			status = "failed"
			statusCode = 0
			outputText = "client_unavailable"
		} else {
			timeout := time.Duration(cfg.WebhookTimeoutMs) * time.Millisecond
			code, snippet, postErr := s.poster(ctx, bot.CallbackURL, headers, bodyBytes, timeout)
			statusCode = code
			if postErr != nil || code < 200 || code >= 300 {
				status = "failed"
				outputText = classifyDeliveryOutcome(false, code, postErr)
			} else if strings.TrimSpace(snippet) != "" {
				outputText = snippet
			}
		}
	} else if cmd == "help" {
		outputText = "commands=" + strings.Join(bot.AllowedCommands, ",")
	}

	latencyMs := s.now().Sub(started).Milliseconds()
	if latencyMs < 0 {
		latencyMs = 0
	}

	return s.store.RecordBotInvocation(ctx, api.BotCommandInvocation{
		BotID:          bot.BotID,
		BotHandle:      bot.Handle,
		ActorAccountID: in.ActorAccountID,
		ActorUID:       in.ActorUID,
		Command:        cmd,
		Args:           in.Args,
		ContextType:    in.ContextType,
		ContextID:      in.ContextID,
		Status:         status,
		StatusCode:     statusCode,
		OutputText:     outputText,
		LatencyMs:      latencyMs,
		CreatedAt:      nowMs,
	})
}

// --- Syndication Feeds (gorilla/feeds) ---

func (s *Service) RenderFeed(ctx context.Context, scope, ref, format string) (api.RenderedFeed, error) {
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.FeedsEnabled {
		return api.RenderedFeed{}, api.ErrFeatureDisabled
	}
	normScope := strings.ToLower(strings.TrimSpace(scope))
	normFormat := strings.ToLower(strings.TrimSpace(format))
	switch normFormat {
	case api.FeedFormatRSS, api.FeedFormatAtom, api.FeedFormatJSON:
	default:
		return api.RenderedFeed{}, api.ErrUnsupportedFormat
	}

	meta := content.SyndicationFeedMeta{
		Title:       fmt.Sprintf("DokiDoki %s/%s", normScope, ref),
		Description: fmt.Sprintf("Syndication:%s:%s", normScope, ref),
		LinkPath:    defaultFeedLinkPath(normScope, ref),
		AuthorName:  "DokiDoki",
	}

	merged := make(map[string]content.SyndicationItem)
	if src, ok := s.syndication.Lookup(normScope); ok {
		srcMeta, srcItems, found, err := src.Fetch(ctx, ref, cfg.FeedMaxItems)
		if err == nil && found {
			if srcMeta.Title != "" {
				meta.Title = srcMeta.Title
			}
			if srcMeta.Description != "" {
				meta.Description = srcMeta.Description
			}
			if srcMeta.LinkPath != "" {
				meta.LinkPath = srcMeta.LinkPath
			}
			if srcMeta.AuthorName != "" {
				meta.AuthorName = srcMeta.AuthorName
			}
			for _, it := range srcItems {
				if it.ID != "" {
					merged[it.ID] = it
				}
			}
		}
	}

	// Enrich user feed header via optional profiles.cards@1 when available.
	if normScope == api.FeedScopeUser && s.profileCards != nil {
		if uid, err := strconv.ParseInt(ref, 10, 64); err == nil && uid > 0 {
			if cards, err := s.profileCards.BatchByUIDs(ctx, []int64{uid}); err == nil {
				if card, ok := cards[uid]; ok {
					displayName := strings.TrimSpace(card.Nickname)
					if displayName == "" {
						displayName = strings.TrimSpace(card.Username)
					}
					if displayName != "" {
						meta.AuthorName = displayName
						if meta.Title == fmt.Sprintf("DokiDoki %s/%s", normScope, ref) {
							meta.Title = displayName
						}
					}
				}
			}
		}
	}

	if s.store != nil {
		persisted, err := s.store.ListSyndicationItems(ctx, normScope, ref, cfg.FeedMaxItems)
		if err != nil {
			return api.RenderedFeed{}, err
		}
		var videoRefs []string
		for _, rec := range persisted {
			if rec.VideoRef != "" {
				videoRefs = append(videoRefs, rec.VideoRef)
			}
		}
		var videoMap map[string]api.VideoCard
		if len(videoRefs) > 0 && s.videoCards != nil {
			if vm, err := s.videoCards.BatchByRefs(ctx, videoRefs); err == nil {
				videoMap = vm
			}
		}
		for _, rec := range persisted {
			title := rec.Title
			linkPath := rec.LinkPath
			if rec.VideoRef != "" && videoMap != nil {
				if vc, ok := videoMap[rec.VideoRef]; ok {
					if title == "" {
						title = vc.Title
					}
					if linkPath == "" && vc.VideoID > 0 {
						linkPath = fmt.Sprintf("/video/kv%d", vc.VideoID)
					}
				}
			}
			merged[rec.ItemID] = content.SyndicationItem{
				ID:          rec.ItemID,
				Title:       title,
				Summary:     rec.Summary,
				ContentHTML: rec.ContentHTML,
				LinkPath:    linkPath,
				AuthorName:  rec.AuthorName,
				CreatedAt:   rec.PublishedAt,
				UpdatedAt:   rec.UpdatedAt,
			}
		}
	}

	items := make([]content.SyndicationItem, 0, len(merged))
	for _, it := range merged {
		items = append(items, it)
	}
	slices.SortFunc(items, func(a, b content.SyndicationItem) int {
		if a.CreatedAt != b.CreatedAt {
			if a.CreatedAt > b.CreatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(items) > cfg.FeedMaxItems {
		items = items[:cfg.FeedMaxItems]
	}

	baseURL := cfg.FeedSiteBaseUrl
	feedTime := time.UnixMilli(0).UTC()
	if len(items) > 0 {
		ts := items[0].UpdatedAt
		if ts <= 0 {
			ts = items[0].CreatedAt
		}
		if ts > 0 {
			feedTime = time.UnixMilli(ts).UTC()
		}
	}

	f := &feeds.Feed{
		Title:       meta.Title,
		Link:        &feeds.Link{Href: joinFeedURL(baseURL, meta.LinkPath)},
		Description: meta.Description,
		Author:      &feeds.Author{Name: meta.AuthorName},
		Created:     feedTime,
		Updated:     feedTime,
		Items:       make([]*feeds.Item, 0, len(items)),
	}
	for _, it := range items {
		created := time.UnixMilli(it.CreatedAt).UTC()
		updated := created
		if it.UpdatedAt > 0 {
			updated = time.UnixMilli(it.UpdatedAt).UTC()
		}
		authorName := it.AuthorName
		if authorName == "" {
			authorName = meta.AuthorName
		}
		f.Items = append(f.Items, &feeds.Item{
			Id:          it.ID,
			Title:       it.Title,
			Link:        &feeds.Link{Href: joinFeedURL(baseURL, it.LinkPath)},
			Description: it.Summary,
			Content:     it.ContentHTML,
			Author:      &feeds.Author{Name: authorName},
			Created:     created,
			Updated:     updated,
		})
	}

	var rendered string
	var contentType string
	var err error
	switch normFormat {
	case api.FeedFormatRSS:
		rendered, err = f.ToRss()
		contentType = "application/rss+xml; charset=utf-8"
	case api.FeedFormatAtom:
		rendered, err = f.ToAtom()
		contentType = "application/atom+xml; charset=utf-8"
	case api.FeedFormatJSON:
		jf := (&feeds.JSON{Feed: f}).JSONFeed()
		jf.Version = "https://jsonfeed.org/version/1.1"
		rendered, err = jf.ToJSON()
		contentType = "application/feed+json; charset=utf-8"
	}
	if err != nil {
		return api.RenderedFeed{}, err
	}

	body := []byte(rendered)
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	return api.RenderedFeed{
		Body:        body,
		ContentType: contentType,
		ETag:        etag,
	}, nil
}

func defaultFeedLinkPath(scope, ref string) string {
	switch scope {
	case api.FeedScopeUser:
		return "/users/" + ref
	case api.FeedScopeAnthology:
		return "/anthologies/" + ref
	case api.FeedScopeCircle:
		return "/circles/" + ref
	case api.FeedScopeTag:
		return "/tags/" + ref
	default:
		return "/"
	}
}

func joinFeedURL(baseURL, relPath string) string {
	trimmed := strings.TrimSpace(relPath)
	if strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "http://") {
		return trimmed
	}
	if trimmed == "" {
		return baseURL
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	return baseURL + trimmed
}

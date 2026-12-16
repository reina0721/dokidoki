// Package hub manages live WebSocket/SSE sessions, room/user subscriptions,
// broker fan-out, priority load-shedding, throttled video room presence counts,
// and quiescent draining.
package hub

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/internal/tickets"
)

const (
	MaxChannelsPerSession     = 16
	DefaultSendBuffer         = 64
	DefaultPrioritySendBuffer = 32
	DefaultPresenceInterval   = 4 * time.Second

	CloseReasonNormal       = "closed"
	CloseReasonDraining     = "server_draining"
	CloseReasonSlowConsumer = "slow_consumer"
)

var (
	ErrDraining            = errors.New("realtime gateway is draining")
	ErrInvalidChannel      = errors.New("invalid realtime channel")
	ErrUnauthorizedChannel = fmt.Errorf("%w: ticket authorization required", ErrInvalidChannel)
	ErrTooManyChannels     = errors.New("channel subscription limit exceeded")
)

// Settings holds static configuration loaded for domains.gateway.engine.
type Settings struct {
	AllowedOrigins []string
	TicketSecret   string
	MasterKey      string
	DataDir        string
}

// LoadSettings parses REALTIME_ALLOWED_ORIGINS and cross-process ticket signing configuration.
func LoadSettings(ctx context.Context, section config.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if section == nil {
		return Settings{}, nil
	}
	var out Settings
	if raw, ok := section.Lookup("REALTIME_ALLOWED_ORIGINS"); ok && strings.TrimSpace(raw) != "" {
		out.AllowedOrigins = ParseOriginList(raw)
	}
	if rawSecret, ok := section.Lookup("REALTIME_TICKET_SECRET"); ok && strings.TrimSpace(rawSecret) != "" {
		trimmed := strings.TrimSpace(rawSecret)
		if len(trimmed) < 16 {
			return Settings{}, &config.FieldError{Field: "REALTIME_TICKET_SECRET"}
		}
		out.TicketSecret = trimmed
	}
	if master, ok := section.Lookup("CONFIG_MASTER_KEY"); ok && strings.TrimSpace(master) != "" {
		out.MasterKey = strings.TrimSpace(master)
	}
	if dataDir, ok := section.Lookup("DATA_DIR"); ok && strings.TrimSpace(dataDir) != "" {
		out.DataDir = filepath.Clean(strings.TrimSpace(dataDir))
	}
	return out, nil
}

func resolveTicketSigningKey(s Settings, random io.Reader) ([]byte, error) {
	if s.TicketSecret != "" {
		sum := sha256.Sum256([]byte(s.TicketSecret))
		return sum[:], nil
	}
	if s.MasterKey != "" {
		root := sha256.Sum256([]byte(s.MasterKey))
		mac := hmac.New(sha256.New, root[:])
		_, _ = io.WriteString(mac, "dokidoki:realtime:ticket:v1")
		return mac.Sum(nil), nil
	}
	if s.DataDir != "" {
		if err := os.MkdirAll(s.DataDir, 0700); err != nil {
			return nil, err
		}
		keyFile := filepath.Join(s.DataDir, ".realtime-ticket.key")
		if raw, err := os.ReadFile(keyFile); err == nil {
			if decoded, decErr := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(raw))); decErr == nil && len(decoded) >= 32 {
				return decoded, nil
			}
		}
		var generated [32]byte
		if _, err := io.ReadFull(entropy.Reader(random), generated[:]); err != nil {
			return nil, err
		}
		encoded := base64.RawURLEncoding.EncodeToString(generated[:])
		if f, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600); err == nil {
			_, writeErr := f.WriteString(encoded + "\n")
			closeErr := f.Close()
			if writeErr == nil && closeErr == nil {
				return generated[:], nil
			}
		}
		if raw, err := os.ReadFile(keyFile); err == nil {
			if decoded, decErr := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(raw))); decErr == nil && len(decoded) >= 32 {
				return decoded, nil
			}
		}
		return generated[:], nil
	}
	return nil, nil
}

// ParseOriginList splits and normalizes a comma-separated origin list.
func ParseOriginList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		norm, ok := NormalizeOrigin(part)
		if !ok || slices.Contains(out, norm) {
			continue
		}
		out = append(out, norm)
	}
	return out
}

// NormalizeOrigin canonicalizes an HTTP(S) or custom hybrid WebView origin string (or "*" wildcard).
func NormalizeOrigin(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if s == "*" {
		return "*", true
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || strings.Contains(u.Host, "*") || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if !isAllowedOriginScheme(scheme) {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
}

func isAllowedOriginScheme(scheme string) bool {
	if scheme == "" {
		return false
	}
	switch scheme {
	case "javascript", "data", "blob", "file", "vbscript", "about":
		return false
	}
	for i, r := range scheme {
		if i == 0 {
			if r < 'a' || r > 'z' {
				return false
			}
			continue
		}
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '+' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

// Options configures Engine construction.
type Options struct {
	Settings           Settings
	Broker             realtime.Broker
	HotCache           hotcache.Factory
	RuntimeCfg         runtimecfg.Reader
	Clock              clock.Source
	Random             io.Reader
	Logger             *slog.Logger
	TicketTTL          time.Duration
	PresenceInterval   time.Duration
	SendBuffer         int
	PrioritySendBuffer int
}

type brokerSub struct {
	unsub    func()
	refCount int
}

type dynamicGatewayConfig struct {
	AllowedOrigins []string `json:"allowedOrigins"`
}

// Engine coordinates tickets, live room/user channels, broker subscriptions,
// priority load-shedding, presence throttling, and graceful drain.
type Engine struct {
	tickets            *tickets.Store
	broker             realtime.Broker
	runtimeCfg         runtimecfg.Reader
	clock              clock.Source
	random             io.Reader
	logger             *slog.Logger
	staticOrigins      []string
	presenceInterval   time.Duration
	sendBuffer         int
	prioritySendBuffer int

	subCtx    context.Context
	subCancel context.CancelFunc

	nextID   atomic.Uint64
	draining atomic.Bool
	activeWG sync.WaitGroup

	mu               sync.Mutex
	sessions         map[string]*session
	rooms            map[string]map[string]*session
	brokerSubs       map[string]*brokerSub
	presenceLastSent map[string]time.Time
	presenceTimers   map[string]*time.Timer
}

// NewEngine constructs an Engine without starting background goroutines or I/O.
func NewEngine(opts Options) (*Engine, error) {
	var staticKey []byte
	if opts.Settings.TicketSecret != "" {
		sum := sha256.Sum256([]byte(opts.Settings.TicketSecret))
		staticKey = sum[:]
	} else if opts.Settings.MasterKey != "" {
		root := sha256.Sum256([]byte(opts.Settings.MasterKey))
		mac := hmac.New(sha256.New, root[:])
		_, _ = io.WriteString(mac, "dokidoki:realtime:ticket:v1")
		staticKey = mac.Sum(nil)
	}
	settingsCopy := opts.Settings
	randomReader := opts.Random
	tStore, err := tickets.NewStore(tickets.Options{
		HotCache:   opts.HotCache,
		Clock:      opts.Clock,
		Random:     opts.Random,
		SigningKey: staticKey,
		SigningKeyResolver: func() ([]byte, error) {
			return resolveTicketSigningKey(settingsCopy, randomReader)
		},
		TTL: opts.TicketTTL,
	})
	if err != nil {
		return nil, err
	}
	pInterval := opts.PresenceInterval
	if pInterval <= 0 {
		pInterval = DefaultPresenceInterval
	}
	sendBuf := opts.SendBuffer
	if sendBuf <= 0 {
		sendBuf = DefaultSendBuffer
	}
	prioBuf := opts.PrioritySendBuffer
	if prioBuf <= 0 {
		prioBuf = DefaultPrioritySendBuffer
	}
	subCtx, subCancel := context.WithCancel(context.Background())
	return &Engine{
		tickets:            tStore,
		broker:             opts.Broker,
		runtimeCfg:         opts.RuntimeCfg,
		clock:              opts.Clock,
		random:             opts.Random,
		logger:             opts.Logger,
		staticOrigins:      slices.Clone(opts.Settings.AllowedOrigins),
		presenceInterval:   pInterval,
		sendBuffer:         sendBuf,
		prioritySendBuffer: prioBuf,
		subCtx:             subCtx,
		subCancel:          subCancel,
		sessions:           make(map[string]*session),
		rooms:              make(map[string]map[string]*session),
		brokerSubs:         make(map[string]*brokerSub),
		presenceLastSent:   make(map[string]time.Time),
		presenceTimers:     make(map[string]*time.Timer),
	}, nil
}

func brokerTopicForChannel(channel string) string {
	if acct, ok := strings.CutPrefix(channel, "user:"); ok {
		return realtime.UserBrokerTopic(acct)
	}
	return realtime.RoomBrokerTopic(channel)
}

func (e *Engine) now() time.Time {
	return clock.Now(e.clock).UTC()
}

func (e *Engine) IsDraining() bool {
	return e.draining.Load()
}

// AllowedOrigins merges static REALTIME_ALLOWED_ORIGINS with optional dynamic runtimecfg overrides.
func (e *Engine) AllowedOrigins(ctx context.Context) []string {
	if e.runtimeCfg != nil {
		cfg, _, err := runtimecfg.Load(ctx, e.runtimeCfg, "realtime.gateway", dynamicGatewayConfig{})
		if err == nil && len(cfg.AllowedOrigins) > 0 {
			out := make([]string, 0, len(cfg.AllowedOrigins))
			for _, item := range cfg.AllowedOrigins {
				if norm, ok := NormalizeOrigin(item); ok && !slices.Contains(out, norm) {
					out = append(out, norm)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return slices.Clone(e.staticOrigins)
}

// ValidateChannel enforces channel naming rules, anonymous public-stream boundaries,
// and cross-user/private room isolation.
func (e *Engine) ValidateChannel(channel, accountID string) error {
	return validateChannelAccess(channel, accountID, nil)
}

func validateChannelAccess(channel, accountID string, granted map[string]bool) error {
	ch := strings.TrimSpace(channel)
	if ch == "" || len(ch) > 160 {
		return ErrInvalidChannel
	}
	prefix, rest, ok := strings.Cut(ch, ":")
	if !ok || rest == "" || len(rest) > 128 {
		return ErrInvalidChannel
	}
	if !isSafeChannelID(rest) {
		return ErrInvalidChannel
	}
	switch prefix {
	case "video":
		return nil
	case "user":
		if accountID == "" || rest != accountID {
			return ErrUnauthorizedChannel
		}
		return nil
	case "room":
		if accountID == "" {
			return ErrUnauthorizedChannel
		}
		if isPrivateRoomID(rest) && !granted[ch] {
			return ErrUnauthorizedChannel
		}
		return nil
	case "private":
		if accountID == "" || !granted[ch] {
			return ErrUnauthorizedChannel
		}
		return nil
	default:
		return ErrInvalidChannel
	}
}

func isPrivateRoomID(id string) bool {
	lower := strings.ToLower(id)
	return lower == "private" || strings.HasPrefix(lower, "private_") || strings.HasPrefix(lower, "private-")
}

func isSafeChannelID(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

func (e *Engine) IssueTicket(ctx context.Context, accountID string, uid int64, requestedChannels []string) (api.TicketGrant, error) {
	if e.IsDraining() {
		return api.TicketGrant{}, ErrDraining
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.TicketGrant{}, ErrUnauthorizedChannel
	}
	if len(requestedChannels) > MaxChannelsPerSession {
		return api.TicketGrant{}, ErrTooManyChannels
	}
	clean := make([]string, 0, len(requestedChannels)+1)
	userChan := "user:" + accountID
	clean = append(clean, userChan)
	for _, ch := range requestedChannels {
		ch = strings.TrimSpace(ch)
		if ch == "" {
			continue
		}
		if err := e.ValidateChannel(ch, accountID); err != nil {
			return api.TicketGrant{}, err
		}
		if !slices.Contains(clean, ch) {
			if len(clean) >= MaxChannelsPerSession {
				return api.TicketGrant{}, ErrTooManyChannels
			}
			clean = append(clean, ch)
		}
	}
	return e.tickets.Issue(ctx, accountID, uid, clean)
}

func (e *Engine) RedeemTicket(ctx context.Context, token string) (api.TicketIdentity, bool) {
	return e.tickets.Consume(ctx, token)
}

func (e *Engine) OpenSession(ctx context.Context, accountID string, uid int64, initialChannels []string) (api.Session, error) {
	return e.OpenSessionWithGrants(ctx, accountID, uid, nil, initialChannels)
}

func (e *Engine) OpenSessionWithGrants(ctx context.Context, accountID string, uid int64, grantedChannels, requestedChannels []string) (api.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if e.IsDraining() {
		return nil, ErrDraining
	}
	accountID = strings.TrimSpace(accountID)
	granted := make(map[string]bool, len(grantedChannels))
	if accountID != "" {
		for _, g := range grantedChannels {
			g = strings.TrimSpace(g)
			if g != "" {
				granted[g] = true
			}
		}
	}

	dedup := make([]string, 0, len(grantedChannels)+len(requestedChannels)+1)
	appendChecked := func(ch string) error {
		ch = strings.TrimSpace(ch)
		if ch == "" {
			return nil
		}
		if err := validateChannelAccess(ch, accountID, granted); err != nil {
			return err
		}
		if !slices.Contains(dedup, ch) {
			if len(dedup) >= MaxChannelsPerSession {
				return ErrTooManyChannels
			}
			dedup = append(dedup, ch)
		}
		return nil
	}

	if accountID != "" {
		if err := appendChecked("user:" + accountID); err != nil {
			return nil, err
		}
	}
	for _, ch := range grantedChannels {
		if err := appendChecked(ch); err != nil {
			return nil, err
		}
	}
	for _, ch := range requestedChannels {
		if err := appendChecked(ch); err != nil {
			return nil, err
		}
	}

	id := "s" + strconv.FormatUint(e.nextID.Add(1), 10)
	sess := &session{
		id:         id,
		accountID:  accountID,
		uid:        uid,
		engine:     e,
		priorityCh: make(chan api.Frame, e.prioritySendBuffer),
		sendCh:     make(chan api.Frame, e.sendBuffer),
		drainCh:    make(chan struct{}),
		evictCh:    make(chan struct{}),
		channels:   make(map[string]bool, len(dedup)),
		granted:    granted,
	}

	e.mu.Lock()
	if e.draining.Load() {
		e.mu.Unlock()
		return nil, ErrDraining
	}
	e.activeWG.Add(1)
	e.sessions[id] = sess
	e.mu.Unlock()

	for _, ch := range dedup {
		if err := sess.Subscribe(ctx, ch); err != nil {
			sess.Close()
			return nil, err
		}
	}
	return sess, nil
}

// PublishRoom publishes an event to a room channel via canonical broker topic when configured or locally otherwise.
func (e *Engine) PublishRoom(ctx context.Context, roomKey, event string, payload []byte) error {
	if roomKey == "" || event == "" {
		return ErrInvalidChannel
	}
	return e.publishEnvelope(ctx, roomKey, event, payload)
}

// PublishUser publishes an event to an authenticated user's channel ("user:<accountId>").
func (e *Engine) PublishUser(ctx context.Context, accountID, event string, payload []byte) error {
	if accountID == "" || event == "" {
		return ErrInvalidChannel
	}
	return e.publishEnvelope(ctx, "user:"+accountID, event, payload)
}

func (e *Engine) publishEnvelope(ctx context.Context, channel, event string, payload []byte) error {
	env := realtime.Envelope{
		Channel:   channel,
		Event:     event,
		Payload:   bytes.Clone(payload),
		Timestamp: e.now().UnixMilli(),
	}
	if e.broker != nil {
		raw, err := realtime.EncodeBrokerFrame("", env)
		if err != nil {
			return err
		}
		return e.broker.Publish(ctx, brokerTopicForChannel(channel), raw)
	}
	e.fanoutFrame(channel, envelopeToFrame(env))
	return nil
}

// RoomOnlineCount returns the current number of local active sessions in roomKey.
func (e *Engine) RoomOnlineCount(roomKey string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.rooms[roomKey])
}

// JitterRetryMillis returns a jittered reconnect backoff in [1000, 4000] ms.
func (e *Engine) JitterRetryMillis() int {
	var b [4]byte
	if _, err := io.ReadFull(entropy.Reader(e.random), b[:]); err != nil {
		return 2000
	}
	n := binary.LittleEndian.Uint32(b[:])
	return 1000 + int(n%3001)
}

// Drain stops accepting new sessions, signals every active session to disconnect cleanly
// (Close 1001 for WebSocket, reconnect event for SSE), and waits up to grace for completion.
func (e *Engine) Drain(ctx context.Context, grace time.Duration) error {
	e.draining.Store(true)

	e.mu.Lock()
	for ch, timer := range e.presenceTimers {
		timer.Stop()
		delete(e.presenceTimers, ch)
	}
	active := make([]*session, 0, len(e.sessions))
	for _, s := range e.sessions {
		s.setCloseReason(CloseReasonDraining)
		active = append(active, s)
	}
	e.mu.Unlock()

	for _, s := range active {
		s.signalDrain()
	}

	waitCtx := ctx
	var cancel context.CancelFunc
	if grace > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, grace)
		defer cancel()
	}

	done := make(chan struct{})
	go func() {
		e.activeWG.Wait()
		close(done)
	}()

	var waitErr error
	select {
	case <-done:
	case <-waitCtx.Done():
		waitErr = waitCtx.Err()
	}

	e.subCancel()
	e.mu.Lock()
	unsubs := make([]func(), 0, len(e.brokerSubs))
	for topic, sub := range e.brokerSubs {
		if sub.unsub != nil {
			unsubs = append(unsubs, sub.unsub)
		}
		delete(e.brokerSubs, topic)
	}
	clear(e.presenceLastSent)
	e.mu.Unlock()

	for _, unsub := range unsubs {
		unsub()
	}
	return waitErr
}

func (e *Engine) subscribeSession(ctx context.Context, s *session, channel string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	channel = strings.TrimSpace(channel)
	if err := validateChannelAccess(channel, s.accountID, s.granted); err != nil {
		return err
	}
	topic := brokerTopicForChannel(channel)

	var (
		needBrokerSub bool
		subEntry      *brokerSub
	)
	e.mu.Lock()
	if s.closed || s.evicted || e.draining.Load() {
		e.mu.Unlock()
		return ErrDraining
	}
	if s.channels[channel] {
		e.mu.Unlock()
		return nil
	}
	if len(s.channels) >= MaxChannelsPerSession {
		e.mu.Unlock()
		return ErrTooManyChannels
	}
	s.channels[channel] = true
	members := e.rooms[channel]
	if members == nil {
		members = make(map[string]*session)
		e.rooms[channel] = members
	}
	members[s.id] = s

	if e.broker != nil {
		if sub, exists := e.brokerSubs[topic]; exists {
			sub.refCount++
		} else {
			subEntry = &brokerSub{refCount: 1}
			e.brokerSubs[topic] = subEntry
			needBrokerSub = true
		}
	}
	shouldPresence := strings.HasPrefix(channel, "video:")
	e.mu.Unlock()

	if needBrokerSub {
		chName := channel
		unsub, err := e.broker.Subscribe(e.subCtx, topic, func(_ context.Context, payload []byte) {
			e.deliverBrokerPayload(chName, payload)
		})
		if err != nil {
			e.unsubscribeSession(s, channel)
			return err
		}
		e.mu.Lock()
		if !e.draining.Load() && e.brokerSubs[topic] == subEntry && subEntry.refCount > 0 {
			subEntry.unsub = unsub
			e.mu.Unlock()
		} else {
			e.mu.Unlock()
			if unsub != nil {
				unsub()
			}
			return nil
		}
	}

	if shouldPresence {
		e.schedulePresence(channel)
	}
	return nil
}

func (e *Engine) detachChannelLocked(s *session, ch string) (unsub func(), shouldPresence bool) {
	if !s.channels[ch] {
		return nil, false
	}
	delete(s.channels, ch)
	if members := e.rooms[ch]; members != nil {
		delete(members, s.id)
		if len(members) == 0 {
			delete(e.rooms, ch)
			delete(e.presenceLastSent, ch)
			if t, ok := e.presenceTimers[ch]; ok {
				t.Stop()
				delete(e.presenceTimers, ch)
			}
		} else if strings.HasPrefix(ch, "video:") {
			shouldPresence = true
		}
	}
	topic := brokerTopicForChannel(ch)
	if sub, exists := e.brokerSubs[topic]; exists {
		sub.refCount--
		if sub.refCount <= 0 {
			unsub = sub.unsub
			delete(e.brokerSubs, topic)
		}
	}
	return unsub, shouldPresence
}

func (e *Engine) detachAllChannelsLocked(s *session) (unsubs []func(), presenceRooms []string) {
	if len(s.channels) == 0 {
		return nil, nil
	}
	channels := make([]string, 0, len(s.channels))
	for ch := range s.channels {
		channels = append(channels, ch)
	}
	for _, ch := range channels {
		unsub, shouldPresence := e.detachChannelLocked(s, ch)
		if unsub != nil {
			unsubs = append(unsubs, unsub)
		}
		if shouldPresence {
			presenceRooms = append(presenceRooms, ch)
		}
	}
	return unsubs, presenceRooms
}

func (e *Engine) unsubscribeSession(s *session, channel string) {
	channel = strings.TrimSpace(channel)
	e.mu.Lock()
	unsub, shouldPresence := e.detachChannelLocked(s, channel)
	e.mu.Unlock()

	if unsub != nil {
		unsub()
	}
	if shouldPresence {
		e.schedulePresence(channel)
	}
}

func (e *Engine) evictSlowSession(s *session) {
	e.mu.Lock()
	if s.closed || s.evicted {
		e.mu.Unlock()
		return
	}
	s.evicted = true
	s.setCloseReason(CloseReasonSlowConsumer)
	unsubs, presenceRooms := e.detachAllChannelsLocked(s)
	e.mu.Unlock()

	s.signalEvict()
	for _, fn := range unsubs {
		fn()
	}
	for _, ch := range presenceRooms {
		e.schedulePresence(ch)
	}
}

func (e *Engine) closeSession(s *session) {
	e.mu.Lock()
	if s.closed {
		e.mu.Unlock()
		return
	}
	s.closed = true
	s.setCloseReason(CloseReasonNormal)
	delete(e.sessions, s.id)
	unsubs, presenceRooms := e.detachAllChannelsLocked(s)
	e.mu.Unlock()

	s.signalDrain()
	for _, fn := range unsubs {
		fn()
	}
	for _, ch := range presenceRooms {
		e.schedulePresence(ch)
	}
	e.activeWG.Done()
}

func (e *Engine) schedulePresence(channel string) {
	if e.IsDraining() {
		return
	}
	now := e.now()
	e.mu.Lock()
	if len(e.rooms[channel]) == 0 {
		delete(e.presenceLastSent, channel)
		e.mu.Unlock()
		return
	}
	last := e.presenceLastSent[channel]
	if last.IsZero() || now.Sub(last) >= e.presenceInterval {
		e.presenceLastSent[channel] = now
		if t, ok := e.presenceTimers[channel]; ok {
			t.Stop()
			delete(e.presenceTimers, channel)
		}
		count := len(e.rooms[channel])
		e.mu.Unlock()
		e.emitPresenceFrame(channel, count, now.UnixMilli())
		return
	}
	if _, pending := e.presenceTimers[channel]; !pending {
		delay := e.presenceInterval - now.Sub(last)
		chName := channel
		e.presenceTimers[chName] = time.AfterFunc(delay, func() {
			if e.IsDraining() {
				return
			}
			ts := e.now()
			e.mu.Lock()
			delete(e.presenceTimers, chName)
			count := len(e.rooms[chName])
			if count == 0 {
				delete(e.presenceLastSent, chName)
				e.mu.Unlock()
				return
			}
			e.presenceLastSent[chName] = ts
			e.mu.Unlock()
			e.emitPresenceFrame(chName, count, ts.UnixMilli())
		})
	}
	e.mu.Unlock()
}

func (e *Engine) emitPresenceFrame(channel string, count int, tsMilli int64) {
	raw, err := json.Marshal(struct {
		Online int `json:"online"`
	}{Online: count})
	if err != nil {
		return
	}
	e.fanoutFrame(channel, api.Frame{
		Channel:   channel,
		Event:     "presence",
		Payload:   raw,
		Timestamp: tsMilli,
	})
}

func (e *Engine) deliverBrokerPayload(channel string, payload []byte) {
	if _, env, ok := realtime.DecodeBrokerFrame(payload); ok {
		if env.Channel == "" {
			env.Channel = channel
		}
		if env.Timestamp == 0 {
			env.Timestamp = e.now().UnixMilli()
		}
		e.fanoutFrame(channel, envelopeToFrame(env))
		return
	}
	var raw []byte
	switch {
	case len(payload) == 0:
		raw = []byte("{}")
	case json.Valid(payload):
		raw = slices.Clone(payload)
	default:
		raw, _ = json.Marshal(string(payload))
	}
	e.fanoutFrame(channel, api.Frame{
		Channel:   channel,
		Event:     "message",
		Payload:   raw,
		Timestamp: e.now().UnixMilli(),
	})
}

func envelopeToFrame(env realtime.Envelope) api.Frame {
	var raw []byte
	switch {
	case len(env.Payload) == 0:
		raw = []byte("{}")
	case json.Valid(env.Payload):
		raw = slices.Clone(env.Payload)
	default:
		raw, _ = json.Marshal(string(env.Payload))
	}
	return api.Frame{
		Channel:   env.Channel,
		Event:     env.Event,
		Payload:   raw,
		Timestamp: env.Timestamp,
	}
}

func (e *Engine) fanoutFrame(channel string, frame api.Frame) {
	critical := realtime.IsCriticalEvent(frame.Event)

	e.mu.Lock()
	members := e.rooms[channel]
	targets := make([]*session, 0, len(members))
	for _, s := range members {
		if !s.closed && !s.evicted {
			targets = append(targets, s)
		}
	}
	e.mu.Unlock()

	if !critical {
		for _, s := range targets {
			select {
			case s.sendCh <- frame:
			default:
				// Drop overflow B-tier frames to shed load without disconnecting active sessions.
			}
		}
		return
	}

	var slow []*session
	for _, s := range targets {
		select {
		case s.priorityCh <- frame:
		default:
			// Critical S-tier buffer overflow: disconnect stalled consumer so it reconnects and resyncs.
			slow = append(slow, s)
		}
	}
	for _, s := range slow {
		e.evictSlowSession(s)
	}
}

type session struct {
	id         string
	accountID  string
	uid        int64
	engine     *Engine
	priorityCh chan api.Frame
	sendCh     chan api.Frame
	drainCh    chan struct{}
	drainOnce  sync.Once
	evictCh    chan struct{}
	evictOnce  sync.Once

	reasonOnce  sync.Once
	closeReason atomic.Value // string

	closed   bool
	evicted  bool
	channels map[string]bool
	granted  map[string]bool
}

func (s *session) ID() string                     { return s.id }
func (s *session) AccountID() string              { return s.accountID }
func (s *session) UID() int64                     { return s.uid }
func (s *session) PrioritySend() <-chan api.Frame { return s.priorityCh }
func (s *session) Send() <-chan api.Frame         { return s.sendCh }
func (s *session) DrainSignal() <-chan struct{}   { return s.drainCh }
func (s *session) EvictSignal() <-chan struct{}   { return s.evictCh }

func (s *session) CloseReason() string {
	if v, ok := s.closeReason.Load().(string); ok {
		return v
	}
	return ""
}

func (s *session) setCloseReason(reason string) {
	s.reasonOnce.Do(func() {
		s.closeReason.Store(reason)
	})
}

func (s *session) Channels() []string {
	s.engine.mu.Lock()
	defer s.engine.mu.Unlock()
	out := make([]string, 0, len(s.channels))
	for ch := range s.channels {
		out = append(out, ch)
	}
	slices.Sort(out)
	return out
}

func (s *session) Subscribe(ctx context.Context, channel string) error {
	return s.engine.subscribeSession(ctx, s, channel)
}

func (s *session) Unsubscribe(channel string) {
	s.engine.unsubscribeSession(s, channel)
}

func (s *session) Close() {
	s.engine.closeSession(s)
}

func (s *session) signalDrain() {
	s.drainOnce.Do(func() {
		close(s.drainCh)
	})
}

func (s *session) signalEvict() {
	s.evictOnce.Do(func() {
		close(s.evictCh)
	})
}

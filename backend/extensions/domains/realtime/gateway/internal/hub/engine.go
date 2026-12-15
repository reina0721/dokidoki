// Package hub manages live WebSocket/SSE sessions, room/user subscriptions,
// broker fan-out, throttled video room presence counts, and quiescent draining.
package hub

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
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
	MaxChannelsPerSession   = 16
	DefaultSendBuffer       = 64
	DefaultPresenceInterval = 4 * time.Second
)

var (
	ErrDraining        = errors.New("realtime gateway is draining")
	ErrInvalidChannel  = errors.New("invalid realtime channel")
	ErrTooManyChannels = errors.New("channel subscription limit exceeded")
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

// NormalizeOrigin canonicalizes an HTTP(S) origin string (or "*" wildcard).
func NormalizeOrigin(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if s == "*" {
		return "*", true
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host), true
}

// Options configures Engine construction.
type Options struct {
	Settings         Settings
	Broker           realtime.Broker
	HotCache         hotcache.Factory
	RuntimeCfg       runtimecfg.Reader
	Clock            clock.Source
	Random           io.Reader
	Logger           *slog.Logger
	TicketTTL        time.Duration
	PresenceInterval time.Duration
}

type brokerSub struct {
	unsub    func()
	refCount int
}

type dynamicGatewayConfig struct {
	AllowedOrigins []string `json:"allowedOrigins"`
}

// Engine coordinates tickets, live room/user channels, broker subscriptions,
// presence throttling, and graceful drain.
type Engine struct {
	tickets          *tickets.Store
	broker           realtime.Broker
	runtimeCfg       runtimecfg.Reader
	clock            clock.Source
	random           io.Reader
	logger           *slog.Logger
	staticOrigins    []string
	presenceInterval time.Duration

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
	return &Engine{
		tickets:          tStore,
		broker:           opts.Broker,
		runtimeCfg:       opts.RuntimeCfg,
		clock:            opts.Clock,
		random:           opts.Random,
		logger:           opts.Logger,
		staticOrigins:    slices.Clone(opts.Settings.AllowedOrigins),
		presenceInterval: pInterval,
		sessions:         make(map[string]*session),
		rooms:            make(map[string]map[string]*session),
		brokerSubs:       make(map[string]*brokerSub),
		presenceLastSent: make(map[string]time.Time),
		presenceTimers:   make(map[string]*time.Timer),
	}, nil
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

// ValidateChannel enforces channel naming rules and prevents cross-user channel hijacking.
func (e *Engine) ValidateChannel(channel, accountID string) error {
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
	case "user":
		if accountID == "" || rest != accountID {
			return ErrInvalidChannel
		}
		return nil
	case "video", "room":
		return nil
	default:
		return ErrInvalidChannel
	}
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
	return e.tickets.Redeem(ctx, token)
}

func (e *Engine) OpenSession(ctx context.Context, accountID string, uid int64, initialChannels []string) (api.Session, error) {
	if e.IsDraining() {
		return nil, ErrDraining
	}
	if len(initialChannels) > MaxChannelsPerSession {
		return nil, ErrTooManyChannels
	}
	dedup := make([]string, 0, len(initialChannels)+1)
	if accountID != "" {
		dedup = append(dedup, "user:"+accountID)
	}
	for _, ch := range initialChannels {
		ch = strings.TrimSpace(ch)
		if ch == "" {
			continue
		}
		if err := e.ValidateChannel(ch, accountID); err != nil {
			return nil, err
		}
		if !slices.Contains(dedup, ch) {
			if len(dedup) >= MaxChannelsPerSession {
				return nil, ErrTooManyChannels
			}
			dedup = append(dedup, ch)
		}
	}

	id := "s" + strconv.FormatUint(e.nextID.Add(1), 10)
	sess := &session{
		id:        id,
		accountID: accountID,
		uid:       uid,
		engine:    e,
		sendCh:    make(chan api.Frame, DefaultSendBuffer),
		drainCh:   make(chan struct{}),
		channels:  make(map[string]bool, len(dedup)),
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

// PublishRoom publishes an event to a room channel via broker when configured or locally otherwise.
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
		Payload:   payload,
		Timestamp: e.now().UnixMilli(),
	}
	if e.broker != nil {
		raw, err := json.Marshal(env)
		if err != nil {
			return err
		}
		return e.broker.Publish(ctx, channel, raw)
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

	// Release any remaining broker subscriptions once drain completes or times out.
	e.mu.Lock()
	for ch, sub := range e.brokerSubs {
		if sub.unsub != nil {
			sub.unsub()
		}
		delete(e.brokerSubs, ch)
	}
	e.mu.Unlock()

	return waitErr
}

func (e *Engine) subscribeSession(ctx context.Context, s *session, channel string) error {
	if err := e.ValidateChannel(channel, s.accountID); err != nil {
		return err
	}

	var needBrokerSub bool
	e.mu.Lock()
	if s.closed {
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
		if sub, exists := e.brokerSubs[channel]; exists {
			sub.refCount++
		} else {
			e.brokerSubs[channel] = &brokerSub{refCount: 1}
			needBrokerSub = true
		}
	}
	shouldPresence := strings.HasPrefix(channel, "video:")
	e.mu.Unlock()

	if needBrokerSub {
		chName := channel
		unsub, err := e.broker.Subscribe(ctx, chName, func(_ context.Context, payload []byte) {
			e.deliverBrokerPayload(chName, payload)
		})
		if err != nil {
			// Roll back membership cleanly on broker subscribe failure.
			e.unsubscribeSession(s, channel)
			return err
		}
		e.mu.Lock()
		if sub, exists := e.brokerSubs[chName]; exists && sub.refCount > 0 {
			sub.unsub = unsub
		} else {
			e.mu.Unlock()
			unsub()
			return nil
		}
		e.mu.Unlock()
	}

	if shouldPresence {
		e.schedulePresence(channel)
	}
	return nil
}

func (e *Engine) unsubscribeSession(s *session, channel string) {
	var unsub func()
	var shouldPresence bool

	e.mu.Lock()
	if !s.channels[channel] {
		e.mu.Unlock()
		return
	}
	delete(s.channels, channel)
	if members := e.rooms[channel]; members != nil {
		delete(members, s.id)
		if len(members) == 0 {
			delete(e.rooms, channel)
			if t, ok := e.presenceTimers[channel]; ok {
				t.Stop()
				delete(e.presenceTimers, channel)
			}
		} else if strings.HasPrefix(channel, "video:") {
			shouldPresence = true
		}
	}
	if sub, exists := e.brokerSubs[channel]; exists {
		sub.refCount--
		if sub.refCount <= 0 {
			unsub = sub.unsub
			delete(e.brokerSubs, channel)
		}
	}
	e.mu.Unlock()

	if unsub != nil {
		unsub()
	}
	if shouldPresence {
		e.schedulePresence(channel)
	}
}

func (e *Engine) closeSession(s *session) {
	e.mu.Lock()
	if s.closed {
		e.mu.Unlock()
		return
	}
	s.closed = true
	delete(e.sessions, s.id)
	channels := make([]string, 0, len(s.channels))
	for ch := range s.channels {
		channels = append(channels, ch)
	}
	var unsubs []func()
	var presenceRooms []string
	for _, ch := range channels {
		delete(s.channels, ch)
		if members := e.rooms[ch]; members != nil {
			delete(members, s.id)
			if len(members) == 0 {
				delete(e.rooms, ch)
				if t, ok := e.presenceTimers[ch]; ok {
					t.Stop()
					delete(e.presenceTimers, ch)
				}
			} else if strings.HasPrefix(ch, "video:") {
				presenceRooms = append(presenceRooms, ch)
			}
		}
		if sub, exists := e.brokerSubs[ch]; exists {
			sub.refCount--
			if sub.refCount <= 0 {
				if sub.unsub != nil {
					unsubs = append(unsubs, sub.unsub)
				}
				delete(e.brokerSubs, ch)
			}
		}
	}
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
	var env realtime.Envelope
	if err := json.Unmarshal(payload, &env); err == nil && env.Event != "" {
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
	if json.Valid(payload) {
		raw = slices.Clone(payload)
	} else {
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
	e.mu.Lock()
	members := e.rooms[channel]
	targets := make([]*session, 0, len(members))
	for _, s := range members {
		targets = append(targets, s)
	}
	e.mu.Unlock()

	for _, s := range targets {
		select {
		case s.sendCh <- frame:
		default:
			// Drop frame for slow consumer to preserve non-blocking fan-out across healthy peers.
		}
	}
}

type session struct {
	id        string
	accountID string
	uid       int64
	engine    *Engine
	sendCh    chan api.Frame
	drainCh   chan struct{}
	drainOnce sync.Once

	closed   bool
	channels map[string]bool
}

func (s *session) ID() string                   { return s.id }
func (s *session) AccountID() string            { return s.accountID }
func (s *session) UID() int64                   { return s.uid }
func (s *session) Send() <-chan api.Frame       { return s.sendCh }
func (s *session) DrainSignal() <-chan struct{} { return s.drainCh }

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

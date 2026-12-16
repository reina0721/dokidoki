package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/internal/hub"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/internal/locales"
)

const (
	DrainHookID            = "realtime-gateway"
	DefaultHeartbeat       = 25 * time.Second
	DefaultSSEWriteTimeout = 10 * time.Second
	maxWSReadBytes         = 16 * 1024
	wsWriteTimeout         = 10 * time.Second
)

// StreamHandlers binds WebSocket, SSE, and graceful drain hooks for domains.gateway.
type StreamHandlers struct {
	Engine            api.Engine
	Responder         transport.Responder
	Admission         admission.Policy
	HeartbeatInterval time.Duration
	SSEWriteTimeout   time.Duration
}

type clientControlFrame struct {
	Type    string `json:"type"`
	Channel string `json:"channel,omitempty"`
}

type wireFrameDTO struct {
	Channel   string          `json:"channel"`
	Event     string          `json:"event"`
	Payload   json.RawMessage `json:"payload"`
	Timestamp int64           `json:"timestamp"`
}

type connectedPayload struct {
	SessionID     string   `json:"sessionId"`
	Authenticated bool     `json:"authenticated"`
	Channels      []string `json:"channels"`
}

type reconnectPayload struct {
	Reason       string `json:"reason"`
	RetryAfterMs int    `json:"retryAfterMs"`
}

// grantSessionOpener is the optional consumer-side capability for preserving signed ticket grants.
type grantSessionOpener interface {
	OpenSessionWithGrants(ctx context.Context, accountID string, uid int64, grantedChannels, requestedChannels []string) (api.Session, error)
}

// prioritySession is the consumer-side capability for S-tier priority frames and slow-consumer eviction signals.
type prioritySession interface {
	PrioritySend() <-chan api.Frame
	EvictSignal() <-chan struct{}
}

func (h StreamHandlers) openStreamSession(ctx context.Context, accountID string, uid int64, ticketChannels, requestedChannels []string) (api.Session, error) {
	if opener, ok := h.Engine.(grantSessionOpener); ok {
		return opener.OpenSessionWithGrants(ctx, accountID, uid, ticketChannels, requestedChannels)
	}
	merged := make([]string, 0, len(ticketChannels)+len(requestedChannels))
	merged = append(merged, ticketChannels...)
	merged = append(merged, requestedChannels...)
	return h.Engine.OpenSession(ctx, accountID, uid, merged)
}

func sessionPriorityChannels(sess api.Session) (prioCh <-chan api.Frame, evictCh <-chan struct{}) {
	if ps, ok := sess.(prioritySession); ok {
		return ps.PrioritySend(), ps.EvictSignal()
	}
	return nil, nil
}

// Register contributes GET /api/v1/realtime/ws and GET /api/v1/realtime/sse to transport.stream.routes@1.
func (h StreamHandlers) Register(routes transport.StreamRoutes) error {
	defs := []transport.StreamRoute{
		{
			ID:             "GET /api/v1/realtime/ws",
			Method:         http.MethodGet,
			Path:           "/api/v1/realtime/ws",
			OperationOwner: "gateway",
			OperationName:  "GET /api/v1/realtime/ws",
			Handle:         http.HandlerFunc(h.handleWS),
		},
		{
			ID:             "GET /api/v1/realtime/sse",
			Method:         http.MethodGet,
			Path:           "/api/v1/realtime/sse",
			OperationOwner: "gateway",
			OperationName:  "GET /api/v1/realtime/sse",
			Handle:         http.HandlerFunc(h.handleSSE),
		},
	}
	for _, rt := range defs {
		if err := routes.AddStreamRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

// DrainHook returns the graceful shutdown hook contributed to realtime.drain@1.
func (h StreamHandlers) DrainHook() realtime.DrainHook {
	return realtime.DrainHook{
		ID:    DrainHookID,
		Drain: h.Engine.Drain,
	}
}

func (h StreamHandlers) heartbeat() time.Duration {
	if h.HeartbeatInterval > 0 {
		return h.HeartbeatInterval
	}
	return DefaultHeartbeat
}

func (h StreamHandlers) sseWriteTimeout() time.Duration {
	if h.SSEWriteTimeout > 0 {
		return h.SSEWriteTimeout
	}
	return DefaultSSEWriteTimeout
}

func (h StreamHandlers) writeErr(w http.ResponseWriter, r *http.Request, status int, retryAfter int, code string) {
	if h.Responder != nil {
		if retryAfter > 0 {
			transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), status, retryAfter, code, nil)
			return
		}
		transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil)
		return
	}
	locale, msg := locales.Catalog().Render(transport.AcceptedLocales(r.Context()), code, nil)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", locale)
	if retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	w.WriteHeader(status)
	// Response writer failure on error envelope cannot be recovered once status is written.
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: code, Message: msg},
	})
}

func (h StreamHandlers) writeOpenSessionErr(w http.ResponseWriter, r *http.Request, accountID string, err error) {
	switch {
	case errors.Is(err, hub.ErrDraining):
		h.writeErr(w, r, http.StatusServiceUnavailable, 5, "gateway.draining")
	case errors.Is(err, hub.ErrTooManyChannels):
		h.writeErr(w, r, http.StatusUnprocessableEntity, 0, "gateway.too_many_channels")
	case errors.Is(err, hub.ErrUnauthorizedChannel):
		status := http.StatusForbidden
		if accountID == "" {
			status = http.StatusUnauthorized
		}
		h.writeErr(w, r, status, 0, "gateway.invalid_channel")
	case errors.Is(err, hub.ErrInvalidChannel):
		h.writeErr(w, r, http.StatusUnprocessableEntity, 0, "gateway.invalid_channel")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, 0, "gateway.service_unavailable")
	}
}

func (h StreamHandlers) validateOrigin(r *http.Request) bool {
	rawOrigin := strings.TrimSpace(r.Header.Get("Origin"))
	if rawOrigin == "" {
		return true
	}
	normOrigin, ok := hub.NormalizeOrigin(rawOrigin)
	if !ok || normOrigin == "*" {
		return false
	}
	allowed := h.Engine.AllowedOrigins(r.Context())
	if len(allowed) > 0 {
		for _, a := range allowed {
			if a == "*" || a == normOrigin {
				return true
			}
		}
		return false
	}
	if h.Admission != nil {
		return admission.AllowOrigin(r.Context(), h.Admission, admission.Interaction)
	}
	originURL, err := url.Parse(normOrigin)
	if err != nil {
		return false
	}
	return (originURL.Scheme == "http" || originURL.Scheme == "https") && strings.EqualFold(originURL.Host, r.Host)
}

func (h StreamHandlers) authenticateHandshake(w http.ResponseWriter, r *http.Request) (accountID string, uid int64, ticketChannels []string, requestedChannels []string, ok bool) {
	if h.Engine.IsDraining() {
		h.writeErr(w, r, http.StatusServiceUnavailable, 5, "gateway.draining")
		return "", 0, nil, nil, false
	}
	if !h.validateOrigin(r) {
		h.writeErr(w, r, http.StatusForbidden, 0, "gateway.origin_denied")
		return "", 0, nil, nil, false
	}

	ticketToken := strings.TrimSpace(r.URL.Query().Get("ticket"))
	if ticketToken != "" {
		id, valid := h.Engine.RedeemTicket(r.Context(), ticketToken)
		if !valid {
			h.writeErr(w, r, http.StatusUnauthorized, 0, "gateway.invalid_ticket")
			return "", 0, nil, nil, false
		}
		accountID = id.AccountID
		uid = id.UID
		ticketChannels = id.Channels
	}

	var subj admission.Subject
	if accountID != "" {
		subj = admission.VerifiedUUID(accountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, subj)
	if !allowed {
		h.writeErr(w, r, http.StatusTooManyRequests, retryAfter, "gateway.rate_limited")
		return "", 0, nil, nil, false
	}
	release()

	return accountID, uid, ticketChannels, parseQueryChannels(r), true
}

func parseQueryChannels(r *http.Request) []string {
	q := r.URL.Query()
	var out []string
	for _, key := range []string{"channel", "channels", "room"} {
		for _, val := range q[key] {
			for _, part := range strings.Split(val, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					out = append(out, trimmed)
				}
			}
		}
	}
	return out
}

func (h StreamHandlers) handleWS(w http.ResponseWriter, r *http.Request) {
	accountID, uid, ticketChannels, requestedChannels, ok := h.authenticateHandshake(w, r)
	if !ok {
		return
	}

	sess, err := h.openStreamSession(r.Context(), accountID, uid, ticketChannels, requestedChannels)
	if err != nil {
		h.writeOpenSessionErr(w, r, accountID, err)
		return
	}
	defer sess.Close()
	prioCh, evictCh := sessionPriorityChannels(sess)

	// Strict CSWSH Origin verification already succeeded above; allow configured cross-origin hosts here.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, 0, "gateway.upgrade_failed")
		return
	}
	conn.SetReadLimit(maxWSReadBytes)

	connCtx, cancelConn := context.WithCancel(r.Context())
	defer cancelConn()

	if err := writeWSFrame(connCtx, conn, makeConnectedFrame(sess)); err != nil {
		// Closing upgraded socket after failed initial write prevents leaking descriptors.
		_ = conn.CloseNow()
		return
	}

	evictDone := make(chan struct{})
	go func() {
		defer close(evictDone)
		select {
		case <-evictCh:
			cancelConn()
			_ = conn.CloseNow()
		case <-connCtx.Done():
		}
	}()
	defer func() {
		cancelConn()
		<-evictDone
	}()

	readErrCh := make(chan error, 1)
	ctrlOutCh := make(chan wireFrameDTO, 4)
	go func() {
		readErrCh <- h.readWSLoop(connCtx, conn, sess, ctrlOutCh)
	}()

	pingTicker := time.NewTicker(h.heartbeat())
	defer pingTicker.Stop()

	for {
		// Priority pass: enforce slow-consumer eviction, server drain, control pongs, and S-tier critical frames ahead of B-tier traffic.
		select {
		case <-evictCh:
			cancelConn()
			_ = conn.CloseNow()
			<-readErrCh
			return
		case <-sess.DrainSignal():
			// Notify WebSocket peer with RFC 6455 Going Away (1001) so clients reconnect with jitter.
			_ = conn.Close(websocket.StatusGoingAway, "server_draining")
			cancelConn()
			<-readErrCh
			return
		case frame := <-ctrlOutCh:
			if err := writeWSFrame(connCtx, conn, frame); err != nil {
				cancelConn()
				_ = conn.CloseNow()
				<-readErrCh
				return
			}
			continue
		case frame := <-prioCh:
			if err := writeWSFrame(connCtx, conn, projectFrame(frame)); err != nil {
				cancelConn()
				_ = conn.CloseNow()
				<-readErrCh
				return
			}
			continue
		default:
		}

		select {
		case <-evictCh:
			cancelConn()
			_ = conn.CloseNow()
			<-readErrCh
			return
		case <-sess.DrainSignal():
			// Notify WebSocket peer with RFC 6455 Going Away (1001) so clients reconnect with jitter.
			_ = conn.Close(websocket.StatusGoingAway, "server_draining")
			cancelConn()
			<-readErrCh
			return
		case err := <-readErrCh:
			cancelConn()
			if err != nil && websocket.CloseStatus(err) == -1 {
				// Peer disconnected abruptly without a close frame; release underlying socket.
				_ = conn.CloseNow()
			}
			return
		case frame := <-ctrlOutCh:
			if err := writeWSFrame(connCtx, conn, frame); err != nil {
				cancelConn()
				_ = conn.CloseNow()
				<-readErrCh
				return
			}
		case frame := <-prioCh:
			if err := writeWSFrame(connCtx, conn, projectFrame(frame)); err != nil {
				cancelConn()
				_ = conn.CloseNow()
				<-readErrCh
				return
			}
		case frame := <-sess.Send():
			if err := writeWSFrame(connCtx, conn, projectFrame(frame)); err != nil {
				cancelConn()
				_ = conn.CloseNow()
				<-readErrCh
				return
			}
		case <-pingTicker.C:
			pingCtx, cancelPing := context.WithTimeout(connCtx, wsWriteTimeout)
			err := conn.Ping(pingCtx)
			cancelPing()
			if err != nil {
				cancelConn()
				_ = conn.CloseNow()
				<-readErrCh
				return
			}
		case <-connCtx.Done():
			// Best-effort normal close handshake after connection context cancels.
			_ = conn.Close(websocket.StatusNormalClosure, "client_closed")
			<-readErrCh
			return
		}
	}
}

func (h StreamHandlers) readWSLoop(ctx context.Context, conn *websocket.Conn, sess api.Session, ctrlOut chan<- wireFrameDTO) error {
	for {
		msgType, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		if msgType != websocket.MessageText {
			continue
		}
		var ctrl clientControlFrame
		if err := json.Unmarshal(data, &ctrl); err != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(ctrl.Type)) {
		case "subscribe":
			if ctrl.Channel != "" {
				// Rejected subscriptions are ignored without crashing healthy active channels.
				_ = sess.Subscribe(ctx, ctrl.Channel)
			}
		case "unsubscribe":
			if ctrl.Channel != "" {
				sess.Unsubscribe(ctrl.Channel)
			}
		case "ping":
			pong := wireFrameDTO{
				Channel:   "system",
				Event:     "pong",
				Payload:   json.RawMessage(`{}`),
				Timestamp: time.Now().UTC().UnixMilli(),
			}
			select {
			case ctrlOut <- pong:
			default:
			}
		}
	}
}

func writeWSFrame(ctx context.Context, conn *websocket.Conn, frame wireFrameDTO) error {
	raw, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	wCtx, cancel := context.WithTimeout(ctx, wsWriteTimeout)
	defer cancel()
	return conn.Write(wCtx, websocket.MessageText, raw)
}

func (h StreamHandlers) handleSSE(w http.ResponseWriter, r *http.Request) {
	accountID, uid, ticketChannels, requestedChannels, ok := h.authenticateHandshake(w, r)
	if !ok {
		return
	}
	flusher, canFlush := w.(http.Flusher)
	if !canFlush {
		h.writeErr(w, r, http.StatusServiceUnavailable, 0, "gateway.upgrade_failed")
		return
	}

	sess, err := h.openStreamSession(r.Context(), accountID, uid, ticketChannels, requestedChannels)
	if err != nil {
		h.writeOpenSessionErr(w, r, accountID, err)
		return
	}
	defer sess.Close()
	prioCh, evictCh := sessionPriorityChannels(sess)

	writeTimeout := h.sseWriteTimeout()

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if err := writeSSEEvent(w, flusher, writeTimeout, "connected", makeConnectedFrame(sess)); err != nil {
		return
	}

	hbTicker := time.NewTicker(h.heartbeat())
	defer hbTicker.Stop()

	for {
		// Priority pass: disconnect evicted stalled clients, emit drain advisories, and flush S-tier critical events before B-tier frames.
		select {
		case <-evictCh:
			return
		case <-sess.DrainSignal():
			retryMs := 2000
			if eng, ok := h.Engine.(*hub.Engine); ok {
				retryMs = eng.JitterRetryMillis()
			}
			_ = writeSSEEvent(w, flusher, writeTimeout, "reconnect", reconnectPayload{
				Reason:       "server_draining",
				RetryAfterMs: retryMs,
			})
			return
		case frame := <-prioCh:
			eventName := sanitizeSSEEvent(frame.Event)
			if err := writeSSEEvent(w, flusher, writeTimeout, eventName, projectFrame(frame)); err != nil {
				return
			}
			continue
		default:
		}

		select {
		case <-evictCh:
			return
		case <-sess.DrainSignal():
			retryMs := 2000
			if eng, ok := h.Engine.(*hub.Engine); ok {
				retryMs = eng.JitterRetryMillis()
			}
			// Emit reconnect advisory before closing SSE response stream cleanly.
			_ = writeSSEEvent(w, flusher, writeTimeout, "reconnect", reconnectPayload{
				Reason:       "server_draining",
				RetryAfterMs: retryMs,
			})
			return
		case frame := <-prioCh:
			eventName := sanitizeSSEEvent(frame.Event)
			if err := writeSSEEvent(w, flusher, writeTimeout, eventName, projectFrame(frame)); err != nil {
				return
			}
		case frame := <-sess.Send():
			eventName := sanitizeSSEEvent(frame.Event)
			if err := writeSSEEvent(w, flusher, writeTimeout, eventName, projectFrame(frame)); err != nil {
				return
			}
		case <-hbTicker.C:
			if err := writeSSEKeepalive(w, flusher, writeTimeout); err != nil {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

func projectFrame(frame api.Frame) wireFrameDTO {
	payload := json.RawMessage("{}")
	if len(frame.Payload) > 0 && json.Valid(frame.Payload) {
		payload = json.RawMessage(frame.Payload)
	}
	return wireFrameDTO{
		Channel:   frame.Channel,
		Event:     frame.Event,
		Payload:   payload,
		Timestamp: frame.Timestamp,
	}
}

func makeConnectedFrame(sess api.Session) wireFrameDTO {
	raw, _ := json.Marshal(connectedPayload{
		SessionID:     sess.ID(),
		Authenticated: sess.AccountID() != "",
		Channels:      sess.Channels(),
	})
	return wireFrameDTO{
		Channel:   "system",
		Event:     "connected",
		Payload:   raw,
		Timestamp: time.Now().UTC().UnixMilli(),
	}
}

func writeSSEEvent(w http.ResponseWriter, flusher http.Flusher, timeout time.Duration, event string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Now().Add(timeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", sanitizeSSEEvent(event), raw); err != nil {
		return err
	}
	if err := rc.Flush(); err != nil {
		if errors.Is(err, http.ErrNotSupported) {
			flusher.Flush()
			return nil
		}
		return err
	}
	return nil
}

func writeSSEKeepalive(w http.ResponseWriter, flusher http.Flusher, timeout time.Duration) error {
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Now().Add(timeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
		return err
	}
	if err := rc.Flush(); err != nil {
		if errors.Is(err, http.ErrNotSupported) {
			flusher.Flush()
			return nil
		}
		return err
	}
	return nil
}

func sanitizeSSEEvent(name string) string {
	cleaned := strings.TrimSpace(name)
	if cleaned == "" || strings.ContainsAny(cleaned, "\r\n") {
		return "message"
	}
	return cleaned
}

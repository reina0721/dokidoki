package httpapi_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/internal/hub"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/internal/locales"
)

type fakeResponder struct{}

func (fakeResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (fakeResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (fakeResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (fakeResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", "5")
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message},
	})
}
func (fakeResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeGuard struct{ principal access.Principal }

func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, g.principal)
	}
}

type memBroker struct {
	mu     sync.Mutex
	nextID int
	subs   map[string]map[int]func(context.Context, []byte)
}

func newMemBroker() *memBroker {
	return &memBroker{subs: map[string]map[int]func(context.Context, []byte){}}
}

func (b *memBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	b.mu.Lock()
	var list []func(context.Context, []byte)
	for _, fn := range b.subs[channel] {
		list = append(list, fn)
	}
	b.mu.Unlock()
	for _, fn := range list {
		fn(ctx, slices.Clone(payload))
	}
	return nil
}

func (b *memBroker) Subscribe(_ context.Context, channel string, handler func(context.Context, []byte)) (func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nextID++
	id := b.nextID
	if b.subs[channel] == nil {
		b.subs[channel] = map[int]func(context.Context, []byte){}
	}
	b.subs[channel][id] = handler
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs[channel], id)
	}, nil
}

type routeMux struct{ mux *http.ServeMux }

func (r routeMux) AddRoute(rt transport.Route) error {
	r.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}
func (r routeMux) AddStreamRoute(rt transport.StreamRoute) error {
	r.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type testWireFrame struct {
	Channel   string          `json:"channel"`
	Event     string          `json:"event"`
	Payload   json.RawMessage `json:"payload"`
	Timestamp int64           `json:"timestamp"`
}

func TestGatewayLocalesCatalogValid(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil {
		t.Fatalf("gateway locale catalog invalid: %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty gateway locale keys")
	}
}

func TestWebSocketTicketOriginPushPresenceAndDrainClose1001(t *testing.T) {
	broker := newMemBroker()
	eng, err := hub.NewEngine(hub.Options{
		Settings:         hub.Settings{AllowedOrigins: []string{"https://web.dokidoki.test"}},
		Broker:           broker,
		PresenceInterval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	rm := routeMux{mux: mux}
	if err := (httpapi.Handlers{
		Engine:    eng,
		Guard:     fakeGuard{principal: access.Principal{AccountID: "acc-77", UID: 77}},
		Responder: fakeResponder{},
	}).Register(rm); err != nil {
		t.Fatal(err)
	}
	streamH := httpapi.StreamHandlers{
		Engine:            eng,
		Responder:         fakeResponder{},
		HeartbeatInterval: 10 * time.Second,
	}
	if err := streamH.Register(rm); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(mux)
	defer srv.Close()

	// 1. Issue a one-time ticket via HTTP POST /api/v1/realtime/tickets.
	reqBody := bytes.NewBufferString(`{"channels":["video:vid-42"]}`)
	resp, err := http.Post(srv.URL+"/api/v1/realtime/tickets", "application/json", reqBody)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 ticket grant, got %d", resp.StatusCode)
	}
	var grantEnv struct {
		Data struct {
			Ticket   string   `json:"ticket"`
			Channels []string `json:"channels"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&grantEnv); err != nil {
		t.Fatal(err)
	}
	ticket := grantEnv.Data.Ticket
	if ticket == "" {
		t.Fatal("expected non-empty ticket")
	}

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/realtime/ws?ticket=" + ticket

	// 2. Evil Origin must be rejected BEFORE WebSocket upgrade (CSWSH defense) without consuming ticket.
	badHeaders := http.Header{"Origin": []string{"https://evil.example.com"}}
	if _, badResp, dialErr := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: badHeaders}); dialErr == nil {
		t.Fatal("expected CSWSH bad origin dial to fail")
	} else if badResp == nil || badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 origin_denied, got resp=%v err=%v", badResp, dialErr)
	}

	// 3. Allowed Origin + valid ticket succeeds.
	goodHeaders := http.Header{"Origin": []string{"https://web.dokidoki.test"}}
	conn, _, err := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: goodHeaders})
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	// Reusing the same one-time ticket must fail with 401.
	if _, reuseResp, reuseErr := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: goodHeaders}); reuseErr == nil {
		t.Fatal("expected reused ticket to fail")
	} else if reuseResp == nil || reuseResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 invalid_ticket on reuse, got resp=%v err=%v", reuseResp, reuseErr)
	}

	readFrame := func() testWireFrame {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("ws read failed: %v", err)
		}
		var f testWireFrame
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatalf("unmarshal frame: %v", err)
		}
		return f
	}

	f0 := readFrame()
	if f0.Event != "connected" {
		t.Fatalf("expected initial connected frame, got %+v", f0)
	}

	if err := eng.PublishUser(t.Context(), "acc-77", "notification", []byte(`{"id":"n1"}`)); err != nil {
		t.Fatal(err)
	}
	if err := eng.PublishRoom(t.Context(), "video:vid-42", "danmaku", []byte(`{"text":"hello"}`)); err != nil {
		t.Fatal(err)
	}

	seenEvents := map[string]bool{}
	deadline := time.Now().Add(3 * time.Second)
	for len(seenEvents) < 3 && time.Now().Before(deadline) {
		f := readFrame()
		seenEvents[f.Event] = true
	}
	for _, want := range []string{"presence", "notification", "danmaku"} {
		if !seenEvents[want] {
			t.Fatalf("missing expected WS event %q, saw %v", want, seenEvents)
		}
	}

	// 4. Trigger Drain hook -> client must observe Close 1001 (StatusGoingAway)!
	drainDone := make(chan error, 1)
	go func() {
		drainDone <- streamH.DrainHook().Drain(t.Context(), 3*time.Second)
	}()

	readCtx, cancelRead := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancelRead()
	_, _, closeErr := conn.Read(readCtx)
	if status := websocket.CloseStatus(closeErr); status != websocket.StatusGoingAway {
		t.Fatalf("expected WebSocket Close 1001 (StatusGoingAway) on Drain, got status=%v err=%v", status, closeErr)
	}
	if err := <-drainDone; err != nil {
		t.Fatalf("drain returned error: %v", err)
	}

	if streamH.DrainHook().ID != "realtime-gateway" {
		t.Fatalf("unexpected drain hook ID: %q", streamH.DrainHook().ID)
	}
	var _ realtime.DrainHook = streamH.DrainHook()
}

func TestSSEStreamingAndReconnectEventOnDrain(t *testing.T) {
	eng, err := hub.NewEngine(hub.Options{
		PresenceInterval: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	streamH := httpapi.StreamHandlers{
		Engine:            eng,
		Responder:         fakeResponder{},
		HeartbeatInterval: 10 * time.Second,
	}
	if err := streamH.Register(routeMux{mux: mux}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(mux)
	defer srv.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/v1/realtime/sse?channel=video:vid-sse", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("unexpected SSE response: status=%d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	scanner := bufio.NewScanner(resp.Body)
	readEvent := func() (string, string) {
		t.Helper()
		var ev, data string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if ev != "" || data != "" {
					return ev, data
				}
				continue
			}
			if after, ok := strings.CutPrefix(line, "event: "); ok {
				ev = after
			} else if after, ok := strings.CutPrefix(line, "data: "); ok {
				data = after
			}
		}
		return ev, data
	}

	ev, _ := readEvent()
	if ev != "connected" {
		t.Fatalf("expected connected SSE event, got %q", ev)
	}

	if err := eng.PublishRoom(t.Context(), "video:vid-sse", "danmaku", []byte(`{"text":"sse-hi"}`)); err != nil {
		t.Fatal(err)
	}

	sawDanmaku := false
	for !sawDanmaku {
		e, d := readEvent()
		if e == "danmaku" && strings.Contains(d, "sse-hi") {
			sawDanmaku = true
		} else if e == "" {
			t.Fatal("SSE stream ended before danmaku event")
		}
	}

	drainDone := make(chan error, 1)
	go func() {
		drainDone <- eng.Drain(t.Context(), 3*time.Second)
	}()

	sawReconnect := false
	for !sawReconnect {
		e, d := readEvent()
		if e == "reconnect" && strings.Contains(d, "server_draining") {
			sawReconnect = true
			break
		}
		if e == "" {
			break
		}
	}
	if !sawReconnect {
		t.Fatal("expected SSE reconnect event on Drain")
	}
	if err := <-drainDone; err != nil {
		t.Fatalf("SSE drain error: %v", err)
	}
}

// contractBrokerPublisher simulates platform/realtimehub publishing via canonical
// contracts/infra/realtime topic helpers and EncodeBrokerFrame without cross-leaf imports.
type contractBrokerPublisher struct {
	origin string
	broker realtime.Broker
}

func (p contractBrokerPublisher) PublishRoom(ctx context.Context, roomKey, event string, payload []byte) error {
	raw, err := realtime.EncodeBrokerFrame(p.origin, realtime.Envelope{
		Channel:   roomKey,
		Event:     event,
		Payload:   slices.Clone(payload),
		Timestamp: time.Now().UTC().UnixMilli(),
	})
	if err != nil {
		return err
	}
	return p.broker.Publish(ctx, realtime.RoomBrokerTopic(roomKey), raw)
}

func (p contractBrokerPublisher) PublishUser(ctx context.Context, accountID, event string, payload []byte) error {
	raw, err := realtime.EncodeBrokerFrame(p.origin, realtime.Envelope{
		Channel:   "user:" + accountID,
		Event:     event,
		Payload:   slices.Clone(payload),
		Timestamp: time.Now().UTC().UnixMilli(),
	})
	if err != nil {
		return err
	}
	return p.broker.Publish(ctx, realtime.UserBrokerTopic(accountID), raw)
}

func TestCrossComponentCanonicalBrokerDeliveryOverWebSocketAndSSE(t *testing.T) {
	broker := newMemBroker()
	pub := contractBrokerPublisher{origin: "hub-node-1", broker: broker}

	eng, err := hub.NewEngine(hub.Options{
		Broker:           broker,
		PresenceInterval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Drain(context.Background(), time.Second) })

	mux := http.NewServeMux()
	rm := routeMux{mux: mux}
	if err := (httpapi.Handlers{
		Engine:    eng,
		Guard:     fakeGuard{principal: access.Principal{AccountID: "acc-split-fix", UID: 501}},
		Responder: fakeResponder{},
	}).Register(rm); err != nil {
		t.Fatal(err)
	}
	streamH := httpapi.StreamHandlers{
		Engine:            eng,
		Responder:         fakeResponder{},
		HeartbeatInterval: time.Hour,
	}
	if err := streamH.Register(rm); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(mux)
	defer srv.Close()

	issueTicket := func() string {
		t.Helper()
		resp, err := http.Post(srv.URL+"/api/v1/realtime/tickets", "application/json", bytes.NewBufferString(`{"channels":["video:vid-split-1"]}`))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("ticket status = %d, want 201", resp.StatusCode)
		}
		var env struct {
			Data struct {
				Ticket string `json:"ticket"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
			t.Fatal(err)
		}
		return env.Data.Ticket
	}

	// Connect WebSocket client.
	wsTicket := issueTicket()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/realtime/ws?ticket=" + wsTicket
	wsConn, _, err := websocket.Dial(t.Context(), wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer func() { _ = wsConn.CloseNow() }()

	readWS := func() testWireFrame {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer cancel()
		_, data, err := wsConn.Read(ctx)
		if err != nil {
			t.Fatalf("ws read failed: %v", err)
		}
		var f testWireFrame
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatalf("ws unmarshal: %v", err)
		}
		return f
	}
	if f := readWS(); f.Event != "connected" {
		t.Fatalf("ws initial event = %q, want connected", f.Event)
	}

	// Connect SSE client.
	sseTicket := issueTicket()
	sseReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/v1/realtime/sse?ticket="+sseTicket, nil)
	if err != nil {
		t.Fatal(err)
	}
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sseResp.Body.Close() }()

	type sseMsg struct {
		event string
		data  string
	}
	sseCh := make(chan sseMsg, 16)
	go func() {
		scanner := bufio.NewScanner(sseResp.Body)
		var ev, data string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if ev != "" || data != "" {
					sseCh <- sseMsg{event: ev, data: data}
					ev, data = "", ""
				}
				continue
			}
			if after, ok := strings.CutPrefix(line, "event: "); ok {
				ev = after
			} else if after, ok := strings.CutPrefix(line, "data: "); ok {
				data = after
			}
		}
		close(sseCh)
	}()

	select {
	case initMsg := <-sseCh:
		if initMsg.event != "connected" {
			t.Fatalf("sse initial event = %q, want connected", initMsg.event)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SSE connected frame")
	}

	// Publish via canonical realtime.Publisher helper -> RoomBrokerTopic & UserBrokerTopic.
	if err := realtime.PublishRoom(t.Context(), pub, "video:vid-split-1", "danmaku.new", []byte(`{"id":"dm-9","text":"canonical"}`)); err != nil {
		t.Fatal(err)
	}
	if err := realtime.PublishUser(t.Context(), pub, "acc-split-fix", "notification.new", []byte(`{"id":"nt-9","unread":1}`)); err != nil {
		t.Fatal(err)
	}

	wsEvents := map[string]string{}
	for len(wsEvents) < 2 {
		f := readWS()
		if f.Event == "presence" {
			continue
		}
		wsEvents[f.Event] = string(f.Payload)
	}
	if wsEvents["danmaku.new"] != `{"id":"dm-9","text":"canonical"}` {
		t.Fatalf("ws danmaku.new payload = %s", wsEvents["danmaku.new"])
	}
	if wsEvents["notification.new"] != `{"id":"nt-9","unread":1}` {
		t.Fatalf("ws notification.new payload = %s", wsEvents["notification.new"])
	}

	sseEvents := map[string]testWireFrame{}
	deadline := time.After(500 * time.Millisecond)
	for len(sseEvents) < 2 {
		select {
		case msg, ok := <-sseCh:
			if !ok {
				t.Fatal("SSE closed unexpectedly")
			}
			if msg.event == "presence" {
				continue
			}
			var wf testWireFrame
			if err := json.Unmarshal([]byte(msg.data), &wf); err != nil {
				t.Fatalf("sse frame json: %v", err)
			}
			sseEvents[msg.event] = wf
		case <-deadline:
			t.Fatalf("timed out waiting for SSE canonical events; got %+v", sseEvents)
		}
	}
	if string(sseEvents["danmaku.new"].Payload) != `{"id":"dm-9","text":"canonical"}` {
		t.Fatalf("sse danmaku.new = %+v", sseEvents["danmaku.new"])
	}
	if string(sseEvents["notification.new"].Payload) != `{"id":"nt-9","unread":1}` {
		t.Fatalf("sse notification.new = %+v", sseEvents["notification.new"])
	}

	// Verify graceful fallback when a raw JSON payload (non-Envelope) arrives on a subscribed broker topic.
	if err := broker.Publish(t.Context(), realtime.RoomBrokerTopic("video:vid-split-1"), []byte(`{"custom":"raw"}`)); err != nil {
		t.Fatal(err)
	}
	fallbackWS := readWS()
	if fallbackWS.Event != "message" || string(fallbackWS.Payload) != `{"custom":"raw"}` {
		t.Fatalf("expected graceful fallback message frame, got %+v", fallbackWS)
	}
}

func TestAnonymousConnectionsRejectedFromRestrictedRooms(t *testing.T) {
	eng, err := hub.NewEngine(hub.Options{PresenceInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Drain(context.Background(), time.Second) })

	mux := http.NewServeMux()
	streamH := httpapi.StreamHandlers{
		Engine:            eng,
		Responder:         fakeResponder{},
		HeartbeatInterval: time.Hour,
	}
	if err := streamH.Register(routeMux{mux: mux}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Anonymous SSE to restricted user:* or room:* must be rejected before streaming starts.
	for _, restricted := range []string{"user:acc-1", "room:lobby", "room:private_party"} {
		resp, err := http.Get(srv.URL + "/api/v1/realtime/sse?channel=" + restricted)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Fatalf("anonymous SSE unexpectedly allowed into restricted channel %q", restricted)
		}
	}

	// Anonymous WS allowed into public video:* read room, but dynamic subscribe to room:* or user:* must be rejected.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/realtime/ws?channel=video:public-v1"
	conn, _, err := websocket.Dial(t.Context(), wsURL, nil)
	if err != nil {
		t.Fatalf("anonymous public video ws dial failed: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read connected frame: %v", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"subscribe","channel":"room:secret-room"}`)); err != nil {
		t.Fatal(err)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatal(err)
	}
	// Once pong arrives, previous subscribe control frame has been processed sequentially by readWSLoop.
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var f testWireFrame
		if err := json.Unmarshal(data, &f); err == nil && f.Event == "pong" {
			break
		}
	}
	if got := eng.RoomOnlineCount("room:secret-room"); got != 0 {
		t.Fatalf("anonymous WS joined restricted room:secret-room (online=%d), want 0", got)
	}
}

type stallingDeadlineResponseWriter struct {
	header           http.Header
	status           atomic.Int32
	deadlineCalls    atomic.Int32
	flushes          atomic.Int32
	stallAfter       int32
	connectedFlushed chan struct{}
	connectedOnce    sync.Once

	mu       sync.Mutex
	deadline time.Time
}

func newStallingDeadlineResponseWriter(stallAfter int32) *stallingDeadlineResponseWriter {
	return &stallingDeadlineResponseWriter{
		header:           make(http.Header),
		stallAfter:       stallAfter,
		connectedFlushed: make(chan struct{}),
	}
}

func (w *stallingDeadlineResponseWriter) Header() http.Header { return w.header }

func (w *stallingDeadlineResponseWriter) WriteHeader(code int) {
	w.status.CompareAndSwap(0, int32(code))
}

func (w *stallingDeadlineResponseWriter) SetWriteDeadline(t time.Time) error {
	w.deadlineCalls.Add(1)
	w.mu.Lock()
	w.deadline = t
	w.mu.Unlock()
	return nil
}

func (w *stallingDeadlineResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	dl := w.deadline
	w.mu.Unlock()
	if dl.IsZero() {
		return 0, os.ErrInvalid
	}
	if w.flushes.Load() >= w.stallAfter {
		wait := time.Until(dl)
		if wait > 0 {
			timer := time.NewTimer(wait)
			<-timer.C
		}
		return 0, os.ErrDeadlineExceeded
	}
	return len(p), nil
}

func (w *stallingDeadlineResponseWriter) Flush() {
	n := w.flushes.Add(1)
	if n == 1 {
		w.connectedOnce.Do(func() { close(w.connectedFlushed) })
	}
}

func (w *stallingDeadlineResponseWriter) FlushError() error {
	n := w.flushes.Add(1)
	if n == 1 {
		w.connectedOnce.Do(func() { close(w.connectedFlushed) })
	}
	if n > w.stallAfter {
		w.mu.Lock()
		dl := w.deadline
		w.mu.Unlock()
		wait := time.Until(dl)
		if wait > 0 {
			timer := time.NewTimer(wait)
			<-timer.C
		}
		return os.ErrDeadlineExceeded
	}
	return nil
}

func TestSSEWriteDeadlineFailureTearsDownStalledStream(t *testing.T) {
	eng, err := hub.NewEngine(hub.Options{PresenceInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Drain(context.Background(), time.Second) })

	mux := http.NewServeMux()
	streamH := httpapi.StreamHandlers{
		Engine:            eng,
		Responder:         fakeResponder{},
		HeartbeatInterval: time.Hour,
		SSEWriteTimeout:   25 * time.Millisecond,
	}
	if err := streamH.Register(routeMux{mux: mux}); err != nil {
		t.Fatal(err)
	}

	reqCtx, cancelReq := context.WithCancel(t.Context())
	defer cancelReq()
	req := httptest.NewRequest(http.MethodGet, "http://dokidoki.test/api/v1/realtime/sse?channel=video:sse-stalled", nil).WithContext(reqCtx)
	rw := newStallingDeadlineResponseWriter(1)

	handlerDone := make(chan struct{})
	go func() {
		defer close(handlerDone)
		mux.ServeHTTP(rw, req)
	}()

	select {
	case <-rw.connectedFlushed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial SSE connected flush")
	}

	// Publish an event -> triggers 2nd write+flush, which stalls past 25ms SSEWriteTimeout and returns ErrDeadlineExceeded.
	if err := eng.PublishRoom(t.Context(), "video:sse-stalled", "danmaku.new", []byte(`{"text":"stall"}`)); err != nil {
		t.Fatal(err)
	}

	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("handleSSE remained pinned despite expired SSE write deadline")
	}

	if calls := rw.deadlineCalls.Load(); calls < 2 {
		t.Fatalf("SetWriteDeadline called %d times, want >= 2 (before each SSE write+flush)", calls)
	}
	if got := eng.RoomOnlineCount("video:sse-stalled"); got != 0 {
		t.Fatalf("RoomOnlineCount after SSE write deadline teardown = %d, want 0", got)
	}
}

func TestSSECriticalBufferOverflowDisconnectsStalledStream(t *testing.T) {
	eng, err := hub.NewEngine(hub.Options{
		PresenceInterval:   time.Hour,
		SendBuffer:         4,
		PrioritySendBuffer: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Drain(context.Background(), time.Second) })

	connectedReady := make(chan struct{})
	secondWriteEntered := make(chan struct{})
	releaseSecondWrite := make(chan struct{})
	var connOnce, secondOnce sync.Once
	rw := &blockingFlushWriter{
		header: make(http.Header),
		onFirstFlush: func() {
			connOnce.Do(func() { close(connectedReady) })
		},
		onSecondWrite: func() {
			secondOnce.Do(func() {
				close(secondWriteEntered)
				<-releaseSecondWrite
			})
		},
	}

	mux := http.NewServeMux()
	streamH := httpapi.StreamHandlers{
		Engine:            eng,
		Responder:         fakeResponder{},
		HeartbeatInterval: time.Hour,
		SSEWriteTimeout:   2 * time.Second,
	}
	if err := streamH.Register(routeMux{mux: mux}); err != nil {
		t.Fatal(err)
	}

	reqCtx, cancelReq := context.WithCancel(t.Context())
	defer cancelReq()
	req := httptest.NewRequest(http.MethodGet, "http://dokidoki.test/api/v1/realtime/sse?channel=video:crit-sse", nil).WithContext(reqCtx)

	done := make(chan struct{})
	go func() {
		defer close(done)
		mux.ServeHTTP(rw, req)
	}()

	select {
	case <-connectedReady:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial SSE flush")
	}
	if err := eng.PublishRoom(t.Context(), "video:crit-sse", "notification.new", []byte(`{"n":1}`)); err != nil {
		t.Fatal(err)
	}
	<-secondWriteEntered

	// Fill PrioritySendBuffer (2 slots) + 1 overflow frame -> triggers immediate slow-consumer eviction!
	for range 3 {
		if err := eng.PublishRoom(t.Context(), "video:crit-sse", "notification.new", []byte(`{"n":99}`)); err != nil {
			t.Fatal(err)
		}
	}
	close(releaseSecondWrite)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("expected SSE stream to terminate after critical S-tier buffer overflow")
	}
	if got := eng.RoomOnlineCount("video:crit-sse"); got != 0 {
		t.Fatalf("RoomOnlineCount = %d, want 0", got)
	}
}

type blockingFlushWriter struct {
	header        http.Header
	writes        atomic.Int32
	onFirstFlush  func()
	onSecondWrite func()
}

func (w *blockingFlushWriter) Header() http.Header              { return w.header }
func (w *blockingFlushWriter) WriteHeader(int)                  {}
func (w *blockingFlushWriter) SetWriteDeadline(time.Time) error { return nil }
func (w *blockingFlushWriter) Flush() {
	if w.writes.Load() == 1 && w.onFirstFlush != nil {
		w.onFirstFlush()
	}
}
func (w *blockingFlushWriter) Write(p []byte) (int, error) {
	n := w.writes.Add(1)
	if n == 2 && w.onSecondWrite != nil {
		w.onSecondWrite()
	}
	return len(p), nil
}

package observationwire_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	stdhttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	systemtelemetry "github.com/reina0721/dokidoki/backend/extensions/system/telemetry"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	httpobservation "github.com/reina0721/dokidoki/backend/tests/observationfixture"
)

type observationHandler struct {
	slog.Handler
	operations        []operation.Info
	registrationError error
}

func (h *observationHandler) RegisterOperations(ops []operation.Info) error {
	h.operations = ops
	return h.registrationError
}

func (h *observationHandler) Handle(ctx context.Context, rec slog.Record) error {
	info, _ := operation.From(ctx)
	rec.Add("identity", info)
	return h.Handler.Handle(ctx, rec)
}

func TestHTTPObservationAcrossDispatchAndRecovery(t *testing.T) {
	var sink bytes.Buffer
	capture := &observationHandler{Handler: slog.NewJSONHandler(&sink, nil)}
	log := slog.New(capture)
	var declared []transport.Route
	var inner operation.Info
	for _, endpoint := range []struct {
		path, name string
		handler    stdhttp.HandlerFunc
	}{
		{"/items/{id}", "lookup", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
			inner, _ = operation.From(r.Context())
			w.WriteHeader(201)
		}},
		{"/panic/{id}", "fail", func(_ stdhttp.ResponseWriter, r *stdhttp.Request) {
			inner, _ = operation.From(r.Context())
			panic("private-panic")
		}},
		{"/slow/{id}", "wait", func(_ stdhttp.ResponseWriter, r *stdhttp.Request) {
			inner, _ = operation.From(r.Context())
			<-r.Context().Done()
		}},
	} {
		declared = append(declared, transport.Route{Method: "GET", Path: endpoint.path, ID: endpoint.name, OperationOwner: "fixture", OperationName: endpoint.name, Handle: endpoint.handler})
	}
	mux, _, err := httpobservation.Build(log, declared...)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, tc := range []struct {
		method, path, owner, op string
		status                  int
		panicked, expired       bool
	}{
		{"GET", "/items/private-id", "fixture", "lookup", 201, false, false},
		{"HEAD", "/items/private-id", "fixture", "lookup", 201, false, false},
		{"OPTIONS", "/items/private-id", "system.http.accept", "method negotiation", 200, false, false},
		{"DELETE", "/items/private-id", "system.http.accept", "method negotiation", 405, false, false},
		{"OPTIONS", "/private-preflight", "system.http.accept", "unmatched", 204, false, false},
		{"PRIVATE-METHOD", "/items/private-id", "system.http.accept", "method negotiation", 501, false, false},
		{"GET", "/private-missing", "system.http.accept", "unmatched", 404, false, false},
		{"GET", "/panic/private-id", "fixture", "fail", 500, true, false},
		{"GET", "/slow/private-id", "fixture", "wait", 504, false, true},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			sink.Reset()
			inner = operation.Info{}
			root := operation.With(t.Context(), operation.Info{Owner: "caller", Name: "prior", TraceLink: "trusted-link", CorrelationID: "private-parent-id"})
			if tc.expired {
				var cancel context.CancelFunc
				root, cancel = context.WithDeadline(root, time.Now().Add(-time.Second))
				defer cancel()
			}
			req := httptest.NewRequestWithContext(root, tc.method, tc.path+"?private-query=1", nil)
			req.Header.Set("X-Request-ID", "private-remote-id")
			req.Header.Set("Traceparent", "private-remote-trace")
			if tc.status == stdhttp.StatusNoContent {
				req.Header.Set("Origin", "http://localhost:3000")
				req.Header.Set("Access-Control-Request-Method", "GET")
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != tc.status || w.Header().Get("X-Request-ID") != "" || strings.Contains(strings.ToLower(sink.String()), "private") {
				t.Fatalf("status %d or input escaped into wire/log", w.Code)
			}
			counts := map[string]int{}
			var id string
			d := json.NewDecoder(&sink)
			for d.More() {
				var event struct {
					Msg, Method string
					Status      int
					Identity    operation.Info
				}
				if err := d.Decode(&event); err != nil {
					t.Fatal(err)
				}
				counts[event.Msg]++
				info := event.Identity
				decoded, err := hex.DecodeString(info.CorrelationID)
				if err != nil || len(decoded) != 16 || (id != "" && id != info.CorrelationID) || info.Owner != tc.owner || info.Name != tc.op || info.TraceLink != "trusted-link" {
					t.Fatalf("wrong event identity %+v", info)
				}
				id = info.CorrelationID
				if event.Msg == "http request" && (event.Status != tc.status || tc.method == "PRIVATE-METHOD" && event.Method != "OTHER") {
					t.Fatal("incorrect access attributes", event)
				}
			}
			wantFaults := 0
			if tc.panicked {
				wantFaults = 1
			}
			if counts["http request"] != 1 || counts["request panicked"] != wantFaults || len(counts) != 1+wantFaults || seen[id] {
				t.Fatalf("wrong events or reused request id: %v", counts)
			}
			seen[id] = true
			if tc.owner == "fixture" && (inner.CorrelationID != id || inner.Name != tc.op || inner.TraceLink != "trusted-link") {
				t.Fatal("handler and completion disagree", inner)
			}
			registered := false
			for _, op := range capture.operations {
				if op.Owner == tc.owner && op.Name == tc.op {
					registered = true
				}
			}
			if !registered {
				t.Fatal("operation was not declared to the handler", tc.owner, tc.op)
			}
		})
	}
}

func TestHTTPRejectsUnregisteredLoggingSchema(t *testing.T) {
	cause := errors.New("fixture registration failure")
	h := &observationHandler{Handler: slog.NewJSONHandler(new(bytes.Buffer), nil), registrationError: cause}
	_, unit, err := httpobservation.Build(slog.New(h))
	if !errors.Is(err, cause) || unit.ID != "" {
		t.Fatal("invalid log schema published a listener", err)
	}
}

func TestPanicAfterResponseCommitKeepsWireAndFaultCount(t *testing.T) {
	var output bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&output, nil))
	_, unit, err := httpobservation.Build(log, transport.Route{ID: "committed", Method: "GET", Path: "/committed", OperationOwner: "test", OperationName: "commit", Handle: stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, _ *stdhttp.Request) {
		w.WriteHeader(stdhttp.StatusAccepted)
		io.WriteString(w, "prefix ")
		panic("private-cause")
	})})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{unit}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	var started struct{ Address string }
	if err := json.Unmarshal(output.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	client := &stdhttp.Client{Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	resp, err := client.Get("http://" + started.Address + "/committed")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 202 || string(raw) != "prefix Internal Server Error\n" {
		t.Fatalf("changed committed response %d %q: %v", resp.StatusCode, raw, err)
	}
	if err := app.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	logs := output.String()
	if strings.Count(logs, `"msg":"http request"`) != 1 || strings.Count(logs, `"msg":"request panicked"`) != 1 || strings.Contains(logs, "HTTP server error") || strings.Contains(logs, "private-cause") {
		t.Fatalf("duplicated fault, omitted completion, or leaked input: %s", logs)
	}
}

func TestSafeProductLoggerReceivesRegisteredDispatch(t *testing.T) {
	events := captureLog(t)
	ports, err := systemtelemetry.BindManaged(systemtelemetry.LoggerInputs{Units: &probeUnit{}, Level: slog.LevelInfo})
	log := ports.Logger
	if err != nil {
		t.Fatal(err)
	}
	declared := transport.Route{ID: "lookup", Method: "GET", Path: "/items/{id}", OperationOwner: "catalog", OperationName: "GET /items/{id}", Handle: stdhttp.HandlerFunc(func(stdhttp.ResponseWriter, *stdhttp.Request) {
		panic("private-payload")
	})}
	mux, _, err := httpobservation.Build(log, declared)
	if err != nil {
		t.Fatal(err)
	}
	const link = "112233445566778899aabbccddeeff00"
	root := operation.With(t.Context(), operation.Info{TraceLink: link})
	req := httptest.NewRequestWithContext(root, "GET", "/items/private-value?private-key=1", nil)
	req.Header.Set("X-Request-ID", "private-correlation")
	mux.ServeHTTP(httptest.NewRecorder(), req)
	lines := events()
	if bytes.Contains(lines, []byte("private")) {
		t.Fatal("private request or panic metadata reached the product sink")
	}
	var id string
	var messages []string
	d := json.NewDecoder(bytes.NewReader(lines))
	for d.More() {
		var event struct {
			Msg, Owner, Operation string
			ID                    string `json:"correlation_id"`
			Trace                 string `json:"trace_id"`
		}
		if err := d.Decode(&event); err != nil {
			t.Fatal(err)
		}
		if (id != "" && id != event.ID) || len(event.ID) != 32 || event.Owner != "catalog" || event.Operation != "GET /items/{id}" || event.Trace != link {
			t.Fatalf("incorrect registered event %+v", event)
		}
		id = event.ID
		messages = append(messages, event.Msg)
	}
	if len(messages) != 2 || messages[0] != "request panicked" || messages[1] != "http request" {
		t.Fatalf("wrong product events %v", messages)
	}
}

type httpResults struct {
	samples            []telemetry.Sample
	active             []int64
	ends               []error
	extract, starts    int
	peer, header, name string
	entry, completion  operation.Info
}

func (o *httpResults) Extract(ctx context.Context, peer, header string) context.Context {
	o.extract++
	o.peer, o.header = peer, header
	o.entry, _ = operation.From(ctx)
	info := o.entry
	info.TraceLink = "112233445566778899aabbccddeeff00"
	return operation.With(ctx, info)
}
func (o *httpResults) Start(ctx context.Context, name string) (context.Context, func(error)) {
	o.starts++
	o.name = name
	return ctx, func(err error) { o.ends = append(o.ends, err) }
}
func (o *httpResults) Record(ctx context.Context, sample telemetry.Sample) {
	o.samples = append(o.samples, sample)
	o.completion, _ = operation.From(ctx)
}
func (o *httpResults) Active(_ context.Context, signal string, delta int64) {
	if signal != "http.server" {
		panic("unexpected signal")
	}
	o.active = append(o.active, delta)
}
func (*httpResults) Inject(context.Context, string) string { panic("unexpected outbound call") }

type observedStore struct {
	httpobservation.CredentialStore
}

func (observedStore) EmailExists(_ context.Context, email string) (bool, error) {
	if email == "failure@example.test" {
		return false, errors.New("private store failure")
	}
	return false, nil
}

type observedIdentity struct{ httpobservation.Subjects }

func (observedIdentity) ValidSession(_ context.Context, _ httpobservation.Subject, token string) (bool, error) {
	if token == "bad-store" {
		return false, errors.New("private proof failure")
	}
	return token == "valid", nil
}
func (observedIdentity) AllowedPath(_ context.Context, subject httpobservation.Subject, _ string) (bool, error) {
	return subject.UUID != "denied", nil
}

type observedSecret func(context.Context, string) (string, bool, error)

func (observedSecret) Configured() bool { return true }
func (read observedSecret) ReadResource(ctx context.Context, name secrets.Resource) (secrets.Text, error) {
	value, present, err := read(ctx, string(name))
	if !present {
		return secrets.Text{State: secrets.Absent}, err
	}
	return secrets.Text{State: secrets.Present, Value: value}, err
}

func TestHTTPMetricsOnActualResultBoundaries(t *testing.T) {
	var sink bytes.Buffer
	log := slog.New(slog.NewTextHandler(&sink, &slog.HandlerOptions{Level: slog.LevelError}))
	var observation httpResults
	var called operation.Info
	source := httpobservation.Sources{Identity: observedIdentity{}, Subjects: observedIdentity{}, Store: observedStore{},
		Secrets: observedSecret(func(ctx context.Context, _ string) (string, bool, error) {
			called, _ = operation.From(ctx)
			return "", false, errors.New("private upstream data")
		}), Ready: func(context.Context) error { return errors.New("private readiness") }}
	panicRoute := transport.Route{ID: "partial", Method: "GET", Path: "/partial", OperationOwner: "fixture", OperationName: "partial", Handle: stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, _ *stdhttp.Request) {
		w.WriteHeader(202)
		io.WriteString(w, "prefix ")
		panic("private panic")
	})}
	timeoutRoute := transport.Route{ID: "slow", Method: "GET", Path: "/slow", OperationOwner: "fixture", OperationName: "slow", Handle: stdhttp.HandlerFunc(func(_ stdhttp.ResponseWriter, r *stdhttp.Request) { <-r.Context().Done() })}
	mux, _, err := httpobservation.BuildObserved(log, &observation, source, panicRoute, timeoutRoute)
	if err != nil {
		t.Fatal(err)
	}
	const secret = "/secret/getStgEnvBackEndSecret"
	const rejected = "{\"success\":false,\"message\":\"获取预生产环境后端环境变量机密失败，用户 Token 校验未通过\",\"result\":{}}\n"
	for _, tc := range []struct {
		path, cookie, category, owner string
		status                        int
		body                          string
	}{
		{"/user/existsCheck?email=invalid", "", "business_failure", "accounts", 200, "{\"success\":false,\"message\":\"查询用户邮箱是否存在时失败：参数不合法\",\"exists\":false}\n"},
		{"/user/existsCheck?email=failure%40example.test", "", "server_error", "accounts", 200, "{\"success\":false,\"message\":\"邮箱查询失败\",\"exists\":false}\n"},
		{"/user/existsCheck?email=new%40example.test", "", "ok", "accounts", 200, "{\"success\":true,\"message\":\"用户邮箱不存在\",\"exists\":false}\n"},
		{"/user/check", "uid=1; token=invalid", "business_failure", "accounts", 200, "{\"success\":false,\"message\":\"用户校验失败！非法用户！\",\"userTokenOk\":false}\n"},
		{"/user/check", "uid=1; token=bad-store", "server_error", "accounts", 200, "{\"success\":false,\"message\":\"用户校验失败！非法用户！\",\"userTokenOk\":false}\n"},
		{secret, "uuid=actor", "business_failure", "secrets", 200, rejected},
		{secret, "uuid=actor; token=invalid", "business_failure", "secrets", 200, rejected},
		{secret, "uuid=actor; token=bad-store", "server_error", "secrets", 200, rejected},
		{secret, "uuid=actor; token=valid", "server_error", "secrets", 200, "{\"success\":false,\"message\":\"获取预生产环境后端环境变量机密时出错，获取数据失败\",\"result\":{}}\n"},
		{secret, "uuid=denied; token=valid", "client_error", "secrets", 403, "用户 UUID: denied 在访问 /secret/getStgEnvBackEndSecret 的权限不足，或者用户不存在"},
		{"/healthz", "", "completed", "probes", 200, "{\"status\":\"ok\"}"},
		{"/readyz", "", "server_error", "probes", 503, "{\"status\":\"unavailable\"}"},
		{"/absent", "", "client_error", "system.http.accept", 404, "404 page not found\n"},
		{"/slow", "", "timeout", "fixture", 504, ""},
		{"/partial", "", "panic", "fixture", 202, "prefix Internal Server Error\n"},
	} {
		t.Run(tc.path+tc.cookie, func(t *testing.T) {
			observation = httpResults{}
			called = operation.Info{}
			sink.Reset()
			ctx := t.Context()
			if tc.path == "/slow" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
			}
			req := httptest.NewRequestWithContext(ctx, "GET", tc.path, nil)
			req.Header.Set("Cookie", tc.cookie)
			req.Header.Set("Traceparent", "fixture-carrier")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.String() != tc.body {
				t.Fatalf("wire %d %q; want %d %q", w.Code, w.Body.String(), tc.status, tc.body)
			}
			if len(observation.samples) != 1 || observation.extract != 1 || observation.starts != 1 || len(observation.ends) != 1 || !slices.Equal(observation.active, []int64{1, -1}) || observation.name != "http.server" {
				t.Fatalf("observation lifecycle %+v", observation)
			}
			sample := observation.samples[0]
			method := "GET"
			if tc.owner == "probes" {
				method = "probe"
			}
			if sample.Signal != "http.server" || sample.Operation != method || sample.Outcome != tc.category || sample.Duration < 0 {
				t.Fatal(sample)
			}
			end := observation.ends[0]
			switch {
			case tc.path == "/healthz":
				if !errors.Is(end, telemetry.ErrRoutineProbe) {
					t.Fatal("successful probe exported", end)
				}
			case tc.category == "business_failure" || tc.category == "completed" || tc.category == "ok":
				if end != nil {
					t.Fatal("unexpected span failure", end)
				}
			default:
				if end == nil || errors.Is(end, telemetry.ErrRoutineProbe) || strings.Contains(end.Error(), "private") {
					t.Fatal("missing/unsafe span failure", end)
				}
			}
			if observation.peer != req.RemoteAddr || observation.header != "fixture-carrier" || observation.completion.Owner != tc.owner || observation.completion.TraceLink != "112233445566778899aabbccddeeff00" || len(observation.entry.CorrelationID) != 32 || observation.entry.CorrelationID != observation.completion.CorrelationID {
				t.Fatal("dispatch lost correlation or extraction", observation)
			}
			if tc.path == secret && tc.cookie == "uuid=actor; token=valid" && called != observation.completion {
				t.Fatal("use case reader lost operation", called, observation.completion)
			}
			if strings.Contains(sink.String(), "http request") || strings.Contains(sink.String(), "private") {
				t.Fatal("unexpected log", sink.String())
			}
		})
	}
}

type failedResponse struct {
	header  stdhttp.Header
	calls   int
	failure error
}

type privateJSONFailure struct{ formatted *int }

func (p privateJSONFailure) Error() string {
	*p.formatted++
	return "private-format"
}

func (p privateJSONFailure) MarshalJSON() ([]byte, error) { return nil, p }

type panickingJSON struct{ err error }

func (p panickingJSON) MarshalJSON() ([]byte, error) { panic(p.err) }

// This middleware fails before the real underlying socket write can observe
// the error. Its v1 JSON consumer still sees the original writer's wire prefix.
type partialJSONWriter struct {
	stdhttp.ResponseWriter
	err   error
	calls *int
}

func (p partialJSONWriter) Unwrap() stdhttp.ResponseWriter { return p.ResponseWriter }
func (p partialJSONWriter) Write(b []byte) (int, error) {
	*p.calls++
	n, _ := p.ResponseWriter.Write(b[:2])
	return n, p.err
}

func TestV1JSONReportsSingleSafeTransportFailure(t *testing.T) {
	var codec httpobservation.JSON
	var badCalls, formatted int
	bad := privateJSONFailure{&formatted}
	observer := new(httpResults)
	var log bytes.Buffer
	src := httpobservation.Sources{Identity: observedIdentity{}, Ready: func(context.Context) error { return nil }, UseJSON: func(j httpobservation.JSON) { codec = j }}
	route := transport.Route{ID: "encoding", Method: "GET", Path: "/encode/{case}", OperationOwner: "fixture", OperationName: "encoding", Handle: stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		switch r.URL.Path {
		case "/encode/value":
			codec.Encode(w, make(chan bool))
		case "/encode/marshal":
			codec.Write(w, bad)
			codec.Write(w, bad)
		case "/encode/prior":
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(202)
			_, _ = io.WriteString(w, "already written")
			codec.Write(w, bad)
		case "/encode/panic":
			codec.Encode(w, panickingJSON{bad})
		case "/encode/short", "/encode/socket":
			var err error
			if r.URL.Path == "/encode/socket" {
				err = bad
			}
			codec.Write(partialJSONWriter{w, err, &badCalls}, "body")
			codec.Encode(w, bad) // the connection failure retains priority
		}
		transport.ReportResult(r.Context(), transport.Succeeded)
	})}
	mux, _, err := httpobservation.BuildObserved(slog.New(slog.NewJSONHandler(&log, nil)), observer, src, route)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, outcome, body, contentType, cache string
		code, writes                            int
	}{
		{"value", "encode_error", "", "application/json; charset=utf-8", "", 200, 0},
		{"marshal", "encode_error", "", "application/json; charset=utf-8", "no-store", 200, 0},
		{"prior", "encode_error", "already written", "text/plain", "", 202, 0},
		{"panic", "panic", "Internal Server Error\n", "text/plain; charset=utf-8", "", 500, 0},
		{"short", "write_error", "\"b", "application/json; charset=utf-8", "no-store", 200, 1},
		{"socket", "write_error", "\"b", "application/json; charset=utf-8", "no-store", 200, 1},
	} {
		t.Run(tc.path, func(t *testing.T) {
			*observer = httpResults{}
			log.Reset()
			badCalls = 0
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", "/encode/"+tc.path, nil))
			header := w.Result().Header
			if w.Code != tc.code || w.Body.String() != tc.body || header.Get("Content-Type") != tc.contentType || header.Get("Cache-Control") != tc.cache || badCalls != tc.writes {
				t.Fatalf("wire changed: status %d, headers %v, body %q, writes %d", w.Code, header, w.Body.String(), badCalls)
			}
			if len(observer.samples) != 1 || observer.samples[0].Outcome != tc.outcome || len(observer.ends) != 1 || observer.ends[0] == nil || strings.Contains(observer.ends[0].Error(), "private") {
				t.Fatal("missing or duplicated safe transport observation")
			}
			wantLogs := 1
			if tc.path == "panic" {
				wantLogs++ // existing recovery diagnostic, in addition to access
			}
			if formatted != 0 || bytes.Contains(log.Bytes(), []byte("private")) || strings.Count(log.String(), "\n") != wantLogs {
				t.Fatal("raw failure was formatted or the access event was duplicated")
			}
		})
	}
}

func TestV1JSONObservesDisconnectedSocket(t *testing.T) {
	var codec httpobservation.JSON
	observer := new(httpResults)
	entered, finished := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	src := httpobservation.Sources{Identity: observedIdentity{}, Ready: func(context.Context) error { return nil }, UseJSON: func(j httpobservation.JSON) { codec = j }}
	route := transport.Route{ID: "disconnected", Method: "GET", Path: "/disconnected", OperationOwner: "fixture", OperationName: "disconnected", Handle: stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		close(entered)
		select {
		case <-r.Context().Done():
			// Exceed net/http's buffer so that ServeHTTP sees the real socket failure.
			codec.Write(w, strings.Repeat("x", 256<<10))
		case <-ctx.Done():
		}
	})}
	mux, _, err := httpobservation.BuildObserved(slog.New(slog.DiscardHandler), observer, src, route)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		defer close(finished)
		mux.ServeHTTP(w, r)
	}))
	defer server.Close()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.(*net.TCPConn).SetLinger(0); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, "GET /disconnected HTTP/1.1\r\nHost: localhost\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("handler did not receive loopback request")
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("handler did not observe the client disconnect")
	}
	if len(observer.samples) != 1 || observer.samples[0].Outcome != "write_error" || len(observer.ends) != 1 || observer.ends[0] == nil {
		t.Fatal("disconnected JSON write did not finish one server observation")
	}
}

func (w *failedResponse) Header() stdhttp.Header    { return w.header }
func (w *failedResponse) WriteHeader(int)           {}
func (w *failedResponse) Write([]byte) (int, error) { w.calls++; return 0, w.failure }

type optionalResponse struct{ *failedResponse }

func (w *optionalResponse) WriteString(string) (int, error)   { w.calls++; return 0, w.failure }
func (w *optionalResponse) ReadFrom(io.Reader) (int64, error) { w.calls++; return 0, w.failure }
func (w *optionalResponse) FlushError() error                 { w.calls++; return w.failure }

func TestHTTPObserverPreservesFailedWriterAndItsOptionalMethods(t *testing.T) {
	observer := new(httpResults)
	fail := errors.New("private socket error")
	sources := httpobservation.Sources{Identity: observedIdentity{}, Subjects: observedIdentity{}, Store: observedStore{}, Ready: func(context.Context) error { return nil }}
	methods := transport.Route{ID: "write", Method: "GET", Path: "/write/{method}", OperationOwner: "fixture", OperationName: "write", Handle: stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		sw, hasString := w.(io.StringWriter)
		rf, hasReadFrom := w.(io.ReaderFrom)
		fl, hasFlushError := w.(interface{ FlushError() error })
		_, hasFlush := w.(stdhttp.Flusher)
		if hasFlush {
			t.Error("added unsupported Flush")
		}
		if r.URL.Path == "/write/plain" {
			if hasString || hasReadFrom || hasFlushError {
				t.Error("plain writer gained optional methods")
			}
			_, err := w.Write([]byte("plain"))
			if !errors.Is(err, fail) {
				t.Error("changed Write error", err)
			}
			return
		}
		if !hasString || !hasReadFrom || !hasFlushError {
			t.Error("optional writer lost methods")
			return
		}
		var err error
		switch r.URL.Path {
		case "/write/string":
			_, err = sw.WriteString("string")
		case "/write/stream":
			_, err = rf.ReadFrom(strings.NewReader("stream"))
		case "/write/flush":
			err = fl.FlushError()
		}
		if !errors.Is(err, fail) {
			t.Error("changed optional writer error", err)
		}
	})}
	mux, _, err := httpobservation.BuildObserved(slog.New(slog.DiscardHandler), observer, sources, methods)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/user/existsCheck?email=invalid", "/write/plain", "/write/string", "/write/stream", "/write/flush"} {
		t.Run(path, func(t *testing.T) {
			*observer = httpResults{}
			underlying := &failedResponse{header: make(stdhttp.Header), failure: fail}
			var w stdhttp.ResponseWriter = underlying
			if path == "/write/string" || path == "/write/stream" || path == "/write/flush" {
				w = &optionalResponse{underlying}
			}
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if underlying.calls != 1 || len(observer.samples) != 1 || observer.samples[0].Outcome != "write_error" || len(observer.ends) != 1 || observer.ends[0] == nil || strings.Contains(observer.ends[0].Error(), "private") {
				t.Fatal("write error was lost, repeated, or leaked", underlying.calls, observer)
			}
		})
	}
}

func TestUntypedHTTPCompletionSharesAccessTiming(t *testing.T) {
	var sink bytes.Buffer
	observer := new(httpResults)
	source := httpobservation.Sources{Identity: observedIdentity{}, Ready: func(context.Context) error { return nil }}
	route := transport.Route{ID: "opaque", Method: "GET", Path: "/opaque", OperationOwner: "fixture", OperationName: "opaque", Handle: stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, _ *stdhttp.Request) {
		io.WriteString(w, `{"success":false,"opaque":"private response"}`)
	})}
	mux, _, err := httpobservation.BuildObserved(slog.New(slog.NewJSONHandler(&sink, nil)), observer, source, route)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/opaque", nil))
	var event struct {
		Msg      string
		Duration int64
		Status   int
	}
	if err := json.Unmarshal(sink.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || w.Body.String() != `{"success":false,"opaque":"private response"}` || len(observer.samples) != 1 || observer.samples[0].Outcome != "completed" || len(observer.ends) != 1 || observer.ends[0] != nil {
		t.Fatal("opaque response changed or was interpreted", w, observer)
	}
	if event.Msg != "http request" || event.Status != 200 || event.Duration != int64(observer.samples[0].Duration) || strings.Contains(sink.String(), "private") {
		t.Fatal("inconsistent measurement", event, observer.samples[0])
	}
}

func captureLog(t *testing.T) func() []byte {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "application.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = file
	t.Cleanup(func() {
		os.Stdout = previous
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	return func() []byte {
		t.Helper()
		b, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}

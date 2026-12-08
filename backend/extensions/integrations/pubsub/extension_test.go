package pubsub_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/pubsub"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type unitRecorder struct {
	units []host.Unit
}

func (r *unitRecorder) Add(u host.Unit) error {
	r.units = append(r.units, u)
	return nil
}

func TestBindMemoryLifecycleFanoutAndQuiesce(t *testing.T) {
	cfg, err := pubsub.Load(t.Context(), configport.Values{
		"PUBSUB_CHANNEL_PREFIX": "doki",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	broker, err := pubsub.Bind(pubsub.Inputs{
		Units:    &rec,
		Settings: cfg,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(rec.units) != 1 || rec.units[0].ID != "integrations.pubsub.broker" {
		t.Fatalf("unexpected units: %+v", rec.units)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	gotCh := make(chan string, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	unsubA, err := broker.Subscribe(t.Context(), "room:1", func(_ context.Context, payload []byte) {
		gotCh <- "a:" + string(payload)
		wg.Done()
	})
	if err != nil {
		t.Fatalf("Subscribe A: %v", err)
	}
	unsubB, err := broker.Subscribe(t.Context(), "room:1", func(_ context.Context, payload []byte) {
		gotCh <- "b:" + string(payload)
		wg.Done()
	})
	if err != nil {
		t.Fatalf("Subscribe B: %v", err)
	}

	if err := broker.Publish(t.Context(), "room:1", []byte("hello")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	wg.Wait()
	unsubA()
	unsubB()

	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
	if err := broker.Publish(t.Context(), "room:1", []byte("after-stop")); err == nil {
		t.Fatalf("expected error publishing after host Stop")
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	cases := []struct {
		name   string
		values configport.Values
		field  string
	}{
		{
			name:   "unsupported driver",
			values: configport.Values{"PUBSUB_DRIVER": "unknown"},
			field:  "PUBSUB_DRIVER",
		},
		{
			name:   "negative db",
			values: configport.Values{"PUBSUB_DB": "-1"},
			field:  "PUBSUB_DB",
		},
		{
			name:   "non-numeric db",
			values: configport.Values{"PUBSUB_DB": "abc"},
			field:  "PUBSUB_DB",
		},
		{
			name:   "addr with whitespace",
			values: configport.Values{"PUBSUB_ADDR": "127.0.0.1:6379 extra"},
			field:  "PUBSUB_ADDR",
		},
		{
			name:   "prefix with newline",
			values: configport.Values{"PUBSUB_CHANNEL_PREFIX": "bad\nprefix"},
			field:  "PUBSUB_CHANNEL_PREFIX",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pubsub.Load(t.Context(), tc.values)
			var fe *configport.FieldError
			if !errors.As(err, &fe) || fe.Field != tc.field {
				t.Fatalf("Load err = %v, want FieldError(%q)", err, tc.field)
			}
		})
	}
}

type fakeRouter struct {
	mu   sync.RWMutex
	top  storage.Topology
	subs map[int]func(storage.Topology)
	next int
}

func newFakeRouter(top storage.Topology) *fakeRouter {
	return &fakeRouter{top: top.Clone(), subs: map[int]func(storage.Topology){}}
}

func (r *fakeRouter) ClusterMode() storage.ClusterMode { return storage.ClusterSingleNode }
func (r *fakeRouter) Snapshot() storage.Topology {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.top.Clone()
}
func (r *fakeRouter) Subscribe(fn func(storage.Topology)) func() {
	r.mu.Lock()
	r.next++
	id := r.next
	r.subs[id] = fn
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.subs, id)
		r.mu.Unlock()
	}
}
func (r *fakeRouter) Update(top storage.Topology) {
	r.mu.Lock()
	r.top = top.Clone()
	fns := make([]func(storage.Topology), 0, len(r.subs))
	for _, fn := range r.subs {
		fns = append(fns, fn)
	}
	r.mu.Unlock()
	for _, fn := range fns {
		fn(top.Clone())
	}
}
func (r *fakeRouter) ResolveRole(role string) (storage.Endpoint, bool) {
	return r.Snapshot().ResolveRole(role)
}
func (r *fakeRouter) ResolveExtension(manifestID, group string, supported ...storage.EngineKind) (storage.Endpoint, error) {
	return r.Snapshot().ResolveExtension(manifestID, group, supported...)
}
func (r *fakeRouter) StoresByKind(kind storage.EngineKind) []storage.Endpoint {
	return r.Snapshot().StoresByKind(kind)
}
func (r *fakeRouter) RedactedView() storage.TopologyView { return r.Snapshot().RedactedView() }

type proberSink struct {
	probers map[string]storage.EndpointProber
}

func (s *proberSink) AddProber(p storage.EndpointProber) error {
	if s.probers == nil {
		s.probers = map[string]storage.EndpointProber{}
	}
	s.probers[p.ID] = p
	return nil
}

type slotReporterSink struct {
	reporters map[string]storage.SlotStatusReporter
}

func (s *slotReporterSink) AddSlotReporter(rep storage.SlotStatusReporter) error {
	if s.reporters == nil {
		s.reporters = map[string]storage.SlotStatusReporter{}
	}
	s.reporters[rep.ID] = rep
	return nil
}

func startFakeNATS(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake nats: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	type natsSub struct {
		conn net.Conn
		sid  string
		mu   *sync.Mutex
	}
	var mu sync.Mutex
	subsBySubject := map[string][]*natsSub{}
	var pubCount atomic.Int32

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var writeMu sync.Mutex
				writeLine := func(s string) error {
					writeMu.Lock()
					defer writeMu.Unlock()
					_, err := io.WriteString(c, s)
					return err
				}
				info := fmt.Sprintf("INFO {\"server_id\":\"FAKE-NATS-1\",\"version\":\"2.10.0\",\"proto\":1,\"host\":\"127.0.0.1\",\"port\":%d,\"max_payload\":1048576}\r\n", ln.Addr().(*net.TCPAddr).Port)
				if err := writeLine(info); err != nil {
					return
				}
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					trimmed := strings.TrimRight(line, "\r\n")
					fields := strings.Fields(trimmed)
					if len(fields) == 0 {
						continue
					}
					switch strings.ToUpper(fields[0]) {
					case "PING":
						if err := writeLine("PONG\r\n"); err != nil {
							return
						}
					case "CONNECT":
						// No reply needed unless verbose.
					case "SUB":
						if len(fields) >= 3 {
							subj := fields[1]
							sid := fields[len(fields)-1]
							mu.Lock()
							subsBySubject[subj] = append(subsBySubject[subj], &natsSub{conn: c, sid: sid, mu: &writeMu})
							mu.Unlock()
						}
					case "UNSUB":
						if len(fields) >= 2 {
							sid := fields[1]
							mu.Lock()
							for subj, list := range subsBySubject {
								kept := list[:0]
								for _, item := range list {
									if item.conn != c || item.sid != sid {
										kept = append(kept, item)
									}
								}
								subsBySubject[subj] = kept
							}
							mu.Unlock()
						}
					case "PUB":
						if len(fields) >= 3 {
							subj := fields[1]
							nBytes, err := strconv.Atoi(fields[len(fields)-1])
							if err != nil {
								return
							}
							buf := make([]byte, nBytes+2)
							if _, err := io.ReadFull(r, buf); err != nil {
								return
							}
							payload := string(buf[:nBytes])
							pubCount.Add(1)
							mu.Lock()
							targets := append([]*natsSub(nil), subsBySubject[subj]...)
							mu.Unlock()
							for _, sub := range targets {
								msg := fmt.Sprintf("MSG %s %s %d\r\n%s\r\n", subj, sub.sid, len(payload), payload)
								sub.mu.Lock()
								_, _ = io.WriteString(sub.conn, msg)
								sub.mu.Unlock()
							}
						}
					}
				}
			}(conn)
		}
	}()

	return "nats://" + ln.Addr().String(), &pubCount
}

func TestPubSubHotSwapReattachesSubscriptionsAndNATSProber(t *testing.T) {
	natsURL, natsPubs := startFakeNATS(t)

	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen dead: %v", err)
	}
	deadURL := "nats://" + deadLn.Addr().String()
	_ = deadLn.Close()

	router := newFakeRouter(storage.Topology{Version: 1})
	cfg, err := pubsub.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	var pSink proberSink
	var rSink slotReporterSink
	broker, err := pubsub.Bind(pubsub.Inputs{
		Units:         &rec,
		Settings:      cfg,
		Topology:      router,
		Probers:       &pSink,
		SlotReporters: &rSink,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}

	// Verify NATS prober (reachable + unreachable).
	natsProber, ok := pSink.probers["nats"]
	if !ok {
		t.Fatalf("expected 'nats' prober registered")
	}
	if res := natsProber.Probe(t.Context(), storage.Endpoint{ID: "n1", Driver: "nats", URI: natsURL}); !res.Reachable || res.Details["serverId"] != "FAKE-NATS-1" {
		t.Fatalf("nats probe failed: %+v", res)
	}
	if res := natsProber.Probe(t.Context(), storage.Endpoint{ID: "n_bad", Driver: "nats", URI: deadURL, Timeout: "200ms"}); res.Reachable || res.Error == "" {
		t.Fatalf("expected unreachable nats probe, got %+v", res)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	// Subscribe while running on zero-config memory broker (Gen 1).
	got := make(chan string, 8)
	unsub, err := broker.Subscribe(t.Context(), "room:live", func(_ context.Context, payload []byte) {
		got <- string(payload)
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	if err := broker.Publish(t.Context(), "room:live", []byte("from-mem-1")); err != nil {
		t.Fatalf("Publish mem: %v", err)
	}
	select {
	case msg := <-got:
		if msg != "from-mem-1" {
			t.Fatalf("got %q, want from-mem-1", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for memory message")
	}

	// Hot-swap to NATS (Gen 2): existing subscription must be transparently re-attached!
	router.Update(storage.Topology{
		Version: 2,
		Stores: map[string]storage.Endpoint{
			"ps_nats": {
				ID:       "ps_nats",
				Driver:   "nats",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityNetworkShared,
				URI:      natsURL,
				Options:  map[string]string{"channelPrefix": "cluster"},
			},
		},
		Bindings: storage.Bindings{PubSub: "ps_nats"},
	})
	if err := broker.Publish(t.Context(), "room:live", []byte("from-nats-2")); err != nil {
		t.Fatalf("Publish nats: %v", err)
	}
	select {
	case msg := <-got:
		if msg != "from-nats-2" {
			t.Fatalf("got %q, want from-nats-2", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for re-attached NATS message")
	}
	if natsPubs.Load() != 1 {
		t.Fatalf("expected 1 publish over NATS, got %d", natsPubs.Load())
	}

	// Failed swap to unreachable NATS preserves Gen 2 and records LastSwapError.
	router.Update(storage.Topology{
		Version: 3,
		Stores: map[string]storage.Endpoint{
			"ps_bad": {
				ID:       "ps_bad",
				Driver:   "nats",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityNetworkShared,
				URI:      deadURL,
				Timeout:  "200ms",
			},
		},
		Bindings: storage.Bindings{PubSub: "ps_bad"},
	})
	statuses := rSink.reporters["pubsub"].Report()
	if len(statuses) != 1 || statuses[0].StoreID != "ps_nats" || statuses[0].ActiveGeneration != 2 || statuses[0].LastSwapError == "" {
		t.Fatalf("unexpected slot status after failed swap: %+v", statuses)
	}

	// Swap back to memory (Gen 3): subscription still re-attaches seamlessly!
	router.Update(storage.Topology{
		Version: 4,
		Stores: map[string]storage.Endpoint{
			"ps_mem": {
				ID:       "ps_mem",
				Driver:   "memory",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityEmbeddedLocal,
			},
		},
		Bindings: storage.Bindings{PubSub: "ps_mem"},
	})
	if err := broker.Publish(t.Context(), "room:live", []byte("from-mem-3")); err != nil {
		t.Fatalf("Publish mem gen3: %v", err)
	}
	select {
	case msg := <-got:
		if msg != "from-mem-3" {
			t.Fatalf("got %q, want from-mem-3", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for re-attached memory gen3 message")
	}

	// Original unsub detaches cleanly from Gen 3.
	unsub()
	if err := broker.Publish(t.Context(), "room:live", []byte("after-unsub")); err != nil {
		t.Fatalf("Publish after unsub: %v", err)
	}
	select {
	case msg := <-got:
		t.Fatalf("received unexpected message after unsub: %q", msg)
	case <-time.After(50 * time.Millisecond):
	}
}

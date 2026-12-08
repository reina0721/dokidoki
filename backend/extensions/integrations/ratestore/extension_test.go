package ratestore_test

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/ratestore"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type unitRecorder struct {
	units []host.Unit
}

func (r *unitRecorder) Add(u host.Unit) error {
	r.units = append(r.units, u)
	return nil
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

func TestBindZeroConfigStartsCleanlyAndEnforcesSlidingWindow(t *testing.T) {
	cfg, err := ratestore.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	var repSink slotReporterSink
	st, err := ratestore.Bind(ratestore.Inputs{
		Units:         &rec,
		Settings:      cfg,
		SlotReporters: &repSink,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(rec.units) != 1 || rec.units[0].ID != "integrations.ratestore.store" {
		t.Fatalf("unexpected units: %+v", rec.units)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	for i := range 2 {
		allowed, retryAfter, err := st.Allow(t.Context(), "login:ip:1.2.3.4", 2, time.Minute)
		if err != nil || !allowed || retryAfter != 0 {
			t.Fatalf("Allow #%d = (%v, %v, %v), want (true, 0, nil)", i+1, allowed, retryAfter, err)
		}
	}
	allowed, retryAfter, err := st.Allow(t.Context(), "login:ip:1.2.3.4", 2, time.Minute)
	if err != nil || allowed || retryAfter <= 0 {
		t.Fatalf("Allow #3 = (%v, %v, %v), want (false, >0, nil)", allowed, retryAfter, err)
	}
	statuses := repSink.reporters["ratestore"].Report()
	if len(statuses) != 1 || statuses[0].Driver != "memory" || statuses[0].ActiveGeneration != 1 {
		t.Fatalf("unexpected slot status: %+v", statuses)
	}

	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
}

func TestBindUnreachableAddrFailsInInitNotBind(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	closedAddr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	cfg, err := ratestore.Load(t.Context(), configport.Values{
		"RATESTORE_ADDR":       closedAddr,
		"RATESTORE_KEY_PREFIX": "rl",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	if _, err := ratestore.Bind(ratestore.Inputs{Units: &rec, Settings: cfg}); err != nil {
		t.Fatalf("Bind must not dial during registration, got %v", err)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := app.Start(ctx); err == nil {
		t.Fatal("expected host.Start Init error for unreachable address")
	}
}

func TestRateStoreHotSwapMemoryToRedisLua(t *testing.T) {
	var mu sync.Mutex
	counts := map[string]int{}
	loadedSHA := ""

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					cmd, err := readRESP(r)
					if err != nil {
						return
					}
					var reply string
					switch strings.ToUpper(cmd[0]) {
					case "HELLO":
						reply = "-ERR unknown command\r\n"
					case "PING":
						reply = "+PONG\r\n"
					case "EVALSHA":
						mu.Lock()
						known := loadedSHA != "" && loadedSHA == cmd[1]
						mu.Unlock()
						if !known {
							reply = "-NOSCRIPT No matching script.\r\n"
						} else {
							limit, _ := strconv.Atoi(cmd[4])
							windowMs, _ := strconv.Atoi(cmd[5])
							mu.Lock()
							if counts[cmd[3]] >= limit {
								reply = fmt.Sprintf("*2\r\n:0\r\n:%d\r\n", windowMs)
							} else {
								counts[cmd[3]]++
								reply = "*2\r\n:1\r\n:0\r\n"
							}
							mu.Unlock()
						}
					case "EVAL":
						limit, _ := strconv.Atoi(cmd[4])
						windowMs, _ := strconv.Atoi(cmd[5])
						sum := sha1.Sum([]byte(cmd[1]))
						mu.Lock()
						loadedSHA = hex.EncodeToString(sum[:])
						if counts[cmd[3]] >= limit {
							reply = fmt.Sprintf("*2\r\n:0\r\n:%d\r\n", windowMs)
						} else {
							counts[cmd[3]]++
							reply = "*2\r\n:1\r\n:0\r\n"
						}
						mu.Unlock()
					default:
						reply = "+OK\r\n"
					}
					if _, err := io.WriteString(c, reply); err != nil {
						return
					}
				}
			}(conn)
		}
	}()

	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen dead: %v", err)
	}
	deadAddr := deadLn.Addr().String()
	_ = deadLn.Close()

	router := newFakeRouter(storage.Topology{Version: 1})
	cfg, err := ratestore.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	var repSink slotReporterSink
	st, err := ratestore.Bind(ratestore.Inputs{
		Units:         &rec,
		Settings:      cfg,
		Topology:      router,
		SlotReporters: &repSink,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	// Gen 1: in-process memory sliding window.
	if ok, _, err := st.Allow(t.Context(), "k1", 1, time.Minute); err != nil || !ok {
		t.Fatalf("Allow mem #1 failed: ok=%v err=%v", ok, err)
	}
	if ok, _, err := st.Allow(t.Context(), "k1", 1, time.Minute); err != nil || ok {
		t.Fatalf("Allow mem #2 should deny: ok=%v err=%v", ok, err)
	}

	// Gen 2: hot-swap to Redis Lua script via RoleCache.
	router.Update(storage.Topology{
		Version: 2,
		Stores: map[string]storage.Endpoint{
			"cache_redis": {
				ID:       "cache_redis",
				Driver:   "redis",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityNetworkShared,
				URI:      "redis://" + ln.Addr().String(),
				Options:  map[string]string{"keyPrefix": "rl"},
			},
		},
		Bindings: storage.Bindings{Cache: "cache_redis"},
	})
	if ok, _, err := st.Allow(t.Context(), "k1", 1, 5*time.Second); err != nil || !ok {
		t.Fatalf("Allow redis #1 failed: ok=%v err=%v", ok, err)
	}
	if ok, retry, err := st.Allow(t.Context(), "k1", 1, 5*time.Second); err != nil || ok || retry != 5*time.Second {
		t.Fatalf("Allow redis #2 = (%v, %v, %v), want (false, 5s, nil)", ok, retry, err)
	}
	mu.Lock()
	got := counts["rl:k1"]
	mu.Unlock()
	if got != 1 {
		t.Fatalf("expected Redis Lua counter 'rl:k1'=1, got %d", got)
	}

	// Failed swap keeps gen 2 active and reports LastSwapError.
	router.Update(storage.Topology{
		Version: 3,
		Stores: map[string]storage.Endpoint{
			"cache_bad": {
				ID:       "cache_bad",
				Driver:   "valkey",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityNetworkShared,
				URI:      deadAddr,
				Timeout:  "200ms",
			},
		},
		Bindings: storage.Bindings{Cache: "cache_bad"},
	})
	statuses := repSink.reporters["ratestore"].Report()
	if len(statuses) != 1 || statuses[0].StoreID != "cache_redis" || statuses[0].ActiveGeneration != 2 || statuses[0].LastSwapError == "" {
		t.Fatalf("unexpected slot status after failed swap: %+v", statuses)
	}
}

func readRESP(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	n, err := strconv.Atoi(strings.TrimPrefix(line, "*"))
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, n)
	for range n {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, err := strconv.Atoi(strings.TrimPrefix(strings.TrimRight(hdr, "\r\n"), "$"))
		if err != nil {
			return nil, err
		}
		buf := make([]byte, size+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		out = append(out, string(buf[:size]))
	}
	return out, nil
}

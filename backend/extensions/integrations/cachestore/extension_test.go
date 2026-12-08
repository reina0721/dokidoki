package cachestore_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cachestore"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type unitRecorder struct {
	units []host.Unit
}

func (r *unitRecorder) Add(u host.Unit) error {
	r.units = append(r.units, u)
	return nil
}

func TestBindDisabledModeStartsCleanlyAndNoOps(t *testing.T) {
	cfg, err := cachestore.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	st, err := cachestore.Bind(cachestore.Inputs{
		Units:    &rec,
		Settings: cfg,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(rec.units) != 1 || rec.units[0].ID != "integrations.cachestore.remote" {
		t.Fatalf("unexpected units: %+v", rec.units)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	val, found, err := st.Get(t.Context(), "video:1")
	if err != nil || found || val != nil {
		t.Fatalf("Get disabled = (%v, %v, %v), want (nil, false, nil)", val, found, err)
	}
	if err := st.Set(t.Context(), "video:1", []byte("data"), time.Minute); err != nil {
		t.Fatalf("Set disabled: %v", err)
	}
	if err := st.Delete(t.Context(), "video:1"); err != nil {
		t.Fatalf("Delete disabled: %v", err)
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

	cfg, err := cachestore.Load(t.Context(), configport.Values{
		"CACHESTORE_ADDR":       closedAddr,
		"CACHESTORE_KEY_PREFIX": "doki",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	if _, err := cachestore.Bind(cachestore.Inputs{Units: &rec, Settings: cfg}); err != nil {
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

func startFakeRedis(t *testing.T) (string, *map[string]string, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	kv := map[string]string{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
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
					case "SET":
						mu.Lock()
						kv[cmd[1]] = cmd[2]
						mu.Unlock()
						reply = "+OK\r\n"
					case "GET":
						mu.Lock()
						v, ok := kv[cmd[1]]
						mu.Unlock()
						if !ok {
							reply = "$-1\r\n"
						} else {
							reply = fmt.Sprintf("$%d\r\n%s\r\n", len(v), v)
						}
					case "DEL":
						mu.Lock()
						deleted := 0
						for _, k := range cmd[1:] {
							if _, ok := kv[k]; ok {
								delete(kv, k)
								deleted++
							}
						}
						mu.Unlock()
						reply = fmt.Sprintf(":%d\r\n", deleted)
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
	return ln.Addr().String(), &kv, &mu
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

func TestCacheStoreHotSwapMemoryToRedisAndProbers(t *testing.T) {
	redisAddr, redisKV, redisMu := startFakeRedis(t)

	// Allocate a guaranteed closed TCP address for negative probe/swap tests.
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen dead: %v", err)
	}
	deadAddr := deadLn.Addr().String()
	_ = deadLn.Close()

	router := newFakeRouter(storage.Topology{Version: 1})
	cfg, err := cachestore.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	var rec unitRecorder
	var pSink proberSink
	var rSink slotReporterSink
	st, err := cachestore.Bind(cachestore.Inputs{
		Units:         &rec,
		Settings:      cfg,
		Topology:      router,
		Probers:       &pSink,
		SlotReporters: &rSink,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}

	// Verify probers registered for memory, redis, valkey.
	var gotIDs []string
	for id := range pSink.probers {
		gotIDs = append(gotIDs, id)
	}
	slices.Sort(gotIDs)
	if !slices.Equal(gotIDs, []string{"memory", "redis", "valkey"}) {
		t.Fatalf("unexpected prober IDs: %v", gotIDs)
	}
	if res := pSink.probers["memory"].Probe(t.Context(), storage.Endpoint{ID: "mem", Driver: "memory"}); !res.Reachable {
		t.Fatalf("memory probe failed: %+v", res)
	}
	if res := pSink.probers["redis"].Probe(t.Context(), storage.Endpoint{ID: "r1", Driver: "redis", URI: "redis://" + redisAddr}); !res.Reachable || res.Details["pong"] != "PONG" {
		t.Fatalf("redis probe failed: %+v", res)
	}
	if res := pSink.probers["valkey"].Probe(t.Context(), storage.Endpoint{ID: "v1", Driver: "valkey", URI: "valkey://" + redisAddr}); !res.Reachable {
		t.Fatalf("valkey probe failed: %+v", res)
	}
	if res := pSink.probers["redis"].Probe(t.Context(), storage.Endpoint{ID: "bad", Driver: "redis", URI: deadAddr, Timeout: "200ms"}); res.Reachable || res.Error == "" {
		t.Fatalf("expected unreachable redis probe, got %+v", res)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	// Zero-config in-process memory cache works out of the box.
	if err := st.Set(t.Context(), "k1", []byte("in-mem"), time.Minute); err != nil {
		t.Fatalf("Set memory: %v", err)
	}
	val, ok, err := st.Get(t.Context(), "k1")
	if err != nil || !ok || !bytes.Equal(val, []byte("in-mem")) {
		t.Fatalf("Get memory = (%q, %v, %v), want (in-mem, true, nil)", val, ok, err)
	}

	// Hot-swap to Valkey/Redis via Topology.Subscribe.
	router.Update(storage.Topology{
		Version: 2,
		Stores: map[string]storage.Endpoint{
			"cache_valkey": {
				ID:       "cache_valkey",
				Driver:   "valkey",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityNetworkShared,
				URI:      "valkey://" + redisAddr,
				Options:  map[string]string{"keyPrefix": "live"},
			},
		},
		Bindings: storage.Bindings{Cache: "cache_valkey"},
	})
	if err := st.Set(t.Context(), "k2", []byte("in-redis"), time.Minute); err != nil {
		t.Fatalf("Set after Redis swap: %v", err)
	}
	val, ok, err = st.Get(t.Context(), "k2")
	if err != nil || !ok || !bytes.Equal(val, []byte("in-redis")) {
		t.Fatalf("Get after Redis swap = (%q, %v, %v)", val, ok, err)
	}
	redisMu.Lock()
	gotRaw := (*redisKV)["live:k2"]
	redisMu.Unlock()
	if gotRaw != "in-redis" {
		t.Fatalf("expected key 'live:k2' in fake Redis, got %q", gotRaw)
	}

	// Failed swap to unreachable Redis must preserve active gen 2 and record LastSwapError.
	router.Update(storage.Topology{
		Version: 3,
		Stores: map[string]storage.Endpoint{
			"cache_broken": {
				ID:       "cache_broken",
				Driver:   "redis",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityNetworkShared,
				URI:      deadAddr,
				Timeout:  "200ms",
			},
		},
		Bindings: storage.Bindings{Cache: "cache_broken"},
	})
	statuses := rSink.reporters["cachestore"].Report()
	if len(statuses) != 1 || statuses[0].StoreID != "cache_valkey" || statuses[0].ActiveGeneration != 2 || statuses[0].LastSwapError == "" {
		t.Fatalf("unexpected slot status after failed swap: %+v", statuses)
	}

	// Hot-swap back to memory cleanly clears LastSwapError and advances generation.
	router.Update(storage.Topology{
		Version: 4,
		Stores: map[string]storage.Endpoint{
			"cache_mem": {
				ID:       "cache_mem",
				Driver:   "memory",
				Kind:     storage.KindEphemeral,
				Locality: storage.LocalityEmbeddedLocal,
			},
		},
		Bindings: storage.Bindings{Cache: "cache_mem"},
	})
	statuses = rSink.reporters["cachestore"].Report()
	if len(statuses) != 1 || statuses[0].Driver != "memory" || statuses[0].ActiveGeneration != 3 || statuses[0].LastSwapError != "" {
		t.Fatalf("unexpected slot status after memory swap: %+v", statuses)
	}
}

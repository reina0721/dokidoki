package coord

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	causalStickinessWindowMs = 2000
	replicaAutoCordonWindow  = 15 * time.Second
	replicaFailureThreshold  = 3
	ewmaAlpha                = 0.2
)

type replicaBackend struct {
	endpoint storageport.Endpoint
	backend  datastoreport.Backend
}

type nodeMetrics struct {
	mu               sync.Mutex
	storeID          string
	driver           string
	kind             storageport.EngineKind
	ewmaLatencyMs    float64
	ewmaErrorRate    float64
	totalCalls       int64
	consecFailures   int
	manualCordon     bool
	topologyCordoned bool
	autoCordonUntil  int64
	lastError        string
	lastCheckedAt    int64
}

type healthTracker struct {
	mu    sync.RWMutex
	nodes map[string]*nodeMetrics
}

func newHealthTracker() *healthTracker {
	return &healthTracker{nodes: map[string]*nodeMetrics{}}
}

func (h *healthTracker) ensure(ep storageport.Endpoint) *nodeMetrics {
	id := strings.TrimSpace(ep.ID)
	if id == "" {
		return nil
	}
	h.mu.RLock()
	m := h.nodes[id]
	h.mu.RUnlock()
	if m != nil {
		return m
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if existing, ok := h.nodes[id]; ok {
		return existing
	}
	m = &nodeMetrics{
		storeID: id,
		driver:  ep.Driver,
		kind:    ep.Kind,
	}
	h.nodes[id] = m
	return m
}

func (h *healthTracker) record(ep storageport.Endpoint, elapsed time.Duration, err error, nowMs int64, isReplica bool) {
	if errors.Is(err, datastoreport.ErrNotFound) || errors.Is(err, datastoreport.ErrDuplicateKey) {
		err = nil
	}
	m := h.ensure(ep)
	if m == nil {
		return
	}
	latMs := float64(elapsed.Microseconds()) / 1000.0
	errSample := 0.0
	if err != nil {
		errSample = 1.0
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if ep.Driver != "" {
		m.driver = ep.Driver
	}
	if ep.Kind != "" {
		m.kind = ep.Kind
	}
	if m.totalCalls == 0 {
		m.ewmaLatencyMs = latMs
		m.ewmaErrorRate = errSample
	} else {
		m.ewmaLatencyMs = ewmaAlpha*latMs + (1.0-ewmaAlpha)*m.ewmaLatencyMs
		m.ewmaErrorRate = ewmaAlpha*errSample + (1.0-ewmaAlpha)*m.ewmaErrorRate
	}
	m.totalCalls++
	m.lastCheckedAt = nowMs
	if err != nil {
		m.consecFailures++
		m.lastError = "datastore operation error"
		if isReplica && m.consecFailures >= replicaFailureThreshold {
			m.autoCordonUntil = nowMs + replicaAutoCordonWindow.Milliseconds()
		}
	} else {
		m.consecFailures = 0
		m.lastError = ""
		if m.autoCordonUntil > 0 && nowMs >= m.autoCordonUntil {
			m.autoCordonUntil = 0
		}
	}
}

func (h *healthTracker) isCordoned(storeID string, nowMs int64) bool {
	h.mu.RLock()
	m := h.nodes[strings.TrimSpace(storeID)]
	h.mu.RUnlock()
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.manualCordon || (m.autoCordonUntil > nowMs)
}

func (h *healthTracker) pickReplica(replicas []replicaBackend, nowMs int64) (replicaBackend, bool) {
	if len(replicas) == 0 {
		return replicaBackend{}, false
	}
	bestIdx := -1
	bestScore := math.MaxFloat64
	for i, rep := range replicas {
		m := h.ensure(rep.endpoint)
		if m == nil {
			continue
		}
		m.mu.Lock()
		cordoned := m.manualCordon || (m.autoCordonUntil > nowMs)
		score := m.ewmaLatencyMs + m.ewmaErrorRate*500.0
		m.mu.Unlock()
		if cordoned {
			continue
		}
		if bestIdx < 0 || score < bestScore {
			bestIdx = i
			bestScore = score
		}
	}
	if bestIdx < 0 {
		return replicaBackend{}, false
	}
	return replicas[bestIdx], true
}

func (h *healthTracker) setManualCordon(storeID string, ep storageport.Endpoint, cordoned bool, nowMs int64) storageport.NodeHealthView {
	if ep.ID == "" {
		ep.ID = strings.TrimSpace(storeID)
	}
	m := h.ensure(ep)
	if m == nil {
		return storageport.NodeHealthView{StoreID: storeID, State: storageport.NodeHealthy}
	}
	m.mu.Lock()
	m.manualCordon = cordoned
	if !cordoned {
		m.topologyCordoned = false
		m.autoCordonUntil = 0
		m.consecFailures = 0
	}
	m.lastCheckedAt = nowMs
	view := m.viewLocked(nowMs)
	m.mu.Unlock()
	return view
}

func (h *healthTracker) syncTopology(top storageport.Topology, nowMs int64) {
	if h == nil {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(top.Stores)) {
		ep := top.Stores[id]
		if !storageport.IsDataStoreKind(ep.Kind) {
			continue
		}
		cordoned := top.IsCordoned(id)
		if !cordoned {
			h.mu.RLock()
			m := h.nodes[id]
			h.mu.RUnlock()
			if m == nil {
				continue
			}
			m.mu.Lock()
			if m.topologyCordoned {
				m.topologyCordoned = false
				m.manualCordon = false
				m.autoCordonUntil = 0
				m.consecFailures = 0
				m.lastCheckedAt = nowMs
			}
			m.mu.Unlock()
			continue
		}
		m := h.ensure(ep)
		if m == nil {
			continue
		}
		m.mu.Lock()
		m.topologyCordoned = true
		m.manualCordon = true
		m.lastCheckedAt = nowMs
		m.mu.Unlock()
	}
}

func (m *nodeMetrics) viewLocked(nowMs int64) storageport.NodeHealthView {
	state := storageport.NodeHealthy
	if m.manualCordon || m.autoCordonUntil > nowMs {
		state = storageport.NodeCordoned
	} else if m.ewmaErrorRate >= 0.2 || m.consecFailures > 0 {
		state = storageport.NodeDegraded
	}
	return storageport.NodeHealthView{
		StoreID:       m.storeID,
		Driver:        m.driver,
		Kind:          m.kind,
		State:         state,
		EwmaLatencyMs: math.Round(m.ewmaLatencyMs*100) / 100,
		ErrorRate:     math.Round(m.ewmaErrorRate*10000) / 10000,
		TotalCalls:    m.totalCalls,
		ManualCordon:  m.manualCordon,
		LastError:     m.lastError,
		LastCheckedAt: m.lastCheckedAt,
	}
}

func (h *healthTracker) snapshot(nowMs int64) []storageport.NodeHealthView {
	h.mu.RLock()
	keys := slices.Sorted(maps.Keys(h.nodes))
	nodes := make([]*nodeMetrics, 0, len(keys))
	for _, k := range keys {
		nodes = append(nodes, h.nodes[k])
	}
	h.mu.RUnlock()

	out := make([]storageport.NodeHealthView, 0, len(nodes))
	for _, m := range nodes {
		m.mu.Lock()
		out = append(out, m.viewLocked(nowMs))
		m.mu.Unlock()
	}
	return out
}

package factory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
)

const (
	defaultSwapTimeout  = 15 * time.Second
	defaultDrainTimeout = 30 * time.Second
	defaultLocalStoreID = "local-default"
	envStoreID          = "env-objectstorage"
)

type blobGen struct {
	gen         uint64
	storeID     string
	driver      string
	fingerprint string
	bundle      *Bundle
	refs        atomic.Int64
	draining    atomic.Bool
	doneCh      chan struct{}
	doneOnce    sync.Once
	closeOnce   sync.Once
	closeErr    error
}

func newBlobGen(gen uint64, storeID, driver, fp string, bundle *Bundle) *blobGen {
	return &blobGen{
		gen:         gen,
		storeID:     storeID,
		driver:      driver,
		fingerprint: fp,
		bundle:      bundle,
		doneCh:      make(chan struct{}),
	}
}

func (g *blobGen) acquire() bool {
	if g == nil || g.draining.Load() {
		return false
	}
	g.refs.Add(1)
	if g.draining.Load() {
		g.release()
		return false
	}
	return true
}

func (g *blobGen) release() {
	if g == nil {
		return
	}
	if g.refs.Add(-1) == 0 && g.draining.Load() {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *blobGen) startDrain() {
	if g == nil {
		return
	}
	g.draining.Store(true)
	if g.refs.Load() == 0 {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *blobGen) closeBundle() error {
	if g == nil || g.bundle == nil {
		return nil
	}
	g.closeOnce.Do(func() {
		g.closeErr = g.bundle.Close()
	})
	return g.closeErr
}

type runtimeOverrides struct {
	PublicBaseURL string `json:"publicBaseUrl"`
	SigningSecret string `json:"signingSecret"`
}

// ProxyOptions configures a hot-swappable object storage proxy.
type ProxyOptions struct {
	Settings   config.Settings
	HTTP       *http.Client
	Gate       dependency.Gate
	Clock      clock.Source
	Random     io.Reader
	Topology   storage.Router
	RuntimeCfg runtimecfg.Reader
}

// Proxy manages dynamic topology-driven hot-swapping for RoleBlob with atomic
// generation cutover and reference-counted draining.
type Proxy struct {
	baseCfg    config.Settings
	httpClient *http.Client
	gate       dependency.Gate
	clock      clock.Source
	random     io.Reader
	topology   storage.Router
	runtimeCfg runtimecfg.Reader

	active    atomic.Pointer[blobGen]
	closed    atomic.Bool
	quiescing atomic.Bool

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()

	statusMu      sync.RWMutex
	nextGen       uint64
	draining      map[uint64]*blobGen
	lastSwapError string
	lastSwapAt    int64

	drainWG  sync.WaitGroup
	stopCh   chan struct{}
	stopOnce sync.Once
}

// NewProxy constructs a hot-swappable blob proxy without performing I/O or spawning goroutines.
func NewProxy(opts ProxyOptions) *Proxy {
	swapCtx, swapCancel := context.WithCancel(context.Background())
	return &Proxy{
		baseCfg:    opts.Settings,
		httpClient: opts.HTTP,
		gate:       opts.Gate,
		clock:      opts.Clock,
		random:     opts.Random,
		topology:   opts.Topology,
		runtimeCfg: opts.RuntimeCfg,
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
		draining:   map[uint64]*blobGen{},
		stopCh:     make(chan struct{}),
	}
}

// Store returns the objectstore.Store view backed by the proxy's active generation.
func (p *Proxy) Store() objectstore.Store {
	return storeView{p: p}
}

// LocalTokens returns the LocalTokenHandler view backed by the proxy's active generation.
func (p *Proxy) LocalTokens() LocalTokenHandler {
	return tokenView{p: p}
}

// Open activates the initial blob adapter from storage.topology (or zero-config local default)
// and subscribes to live topology updates (preferring pre-publication SubscribePrepare).
func (p *Proxy) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.closed.Load() || p.quiescing.Load() {
		return objectstore.ErrUnavailable
	}

	var (
		ep           storage.Endpoint
		hasTop       bool
		verifyRemote bool
		unsub        func()
	)
	if p.topology != nil {
		if pr, ok := p.topology.(storage.PreparingRouter); ok {
			top, u, err := pr.SubscribePrepare(p.prepareTopology)
			if err != nil {
				return err
			}
			unsub = u
			ep, hasTop = top.ResolveRole(storage.RoleBlob)
			verifyRemote = hasTop
		} else {
			ep, hasTop = p.topology.ResolveRole(storage.RoleBlob)
			verifyRemote = hasTop
		}
	}
	if err := p.applyTarget(ctx, ep, hasTop, verifyRemote); err != nil {
		if unsub != nil {
			unsub()
		}
		return err
	}

	if p.topology != nil {
		if unsub == nil {
			unsub = p.topology.Subscribe(p.onTopologyChanged)
		}
		p.unsubMu.Lock()
		if p.closed.Load() || p.quiescing.Load() {
			p.unsubMu.Unlock()
			unsub()
		} else {
			p.unsub = unsub
			p.unsubMu.Unlock()
		}
	}
	return nil
}

// Quiesce unsubscribes from topology updates, stops new admission, and waits for
// all in-flight operations to drain.
func (p *Proxy) Quiesce(ctx context.Context) error {
	p.quiescing.Store(true)
	p.unsubscribe()
	p.swapCancel()

	p.swapMu.Lock()
	p.closed.Store(true)
	gens := p.snapshotGenerationsLocked()
	p.swapMu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}

	var errs []error
	for _, g := range gens {
		select {
		case <-g.doneCh:
		case <-ctx.Done():
			errs = append(errs, ctx.Err())
		}
	}
	if err := p.waitDrainWorkers(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and closes every active and draining adapter cleanly.
func (p *Proxy) Close(ctx context.Context) error {
	p.quiescing.Store(true)
	p.unsubscribe()
	p.swapCancel()

	p.swapMu.Lock()
	p.closed.Store(true)
	gens := p.snapshotGenerationsLocked()
	p.active.Store(nil)
	p.statusMu.Lock()
	clear(p.draining)
	p.statusMu.Unlock()
	p.swapMu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}
	p.stopOnce.Do(func() { close(p.stopCh) })

	for _, g := range gens {
		select {
		case <-g.doneCh:
		case <-ctx.Done():
		}
	}
	_ = p.waitDrainWorkers(ctx) // Drain workers exit on stopCh; errors are non-fatal during shutdown.

	var errs []error
	for _, g := range gens {
		if err := g.closeBundle(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SlotStatuses reports live active generation and draining diagnostics for RoleBlob.
func (p *Proxy) SlotStatuses() []storage.SlotStatus {
	cur := p.active.Load()
	p.statusMu.RLock()
	st := storage.SlotStatus{
		Slot:                storage.RoleBlob,
		Scope:               "objectstorage",
		DrainingGenerations: len(p.draining),
		LastSwapError:       p.lastSwapError,
		LastSwapAt:          p.lastSwapAt,
	}
	p.statusMu.RUnlock()
	if cur != nil {
		st.StoreID = cur.storeID
		st.Driver = cur.driver
		st.ActiveGeneration = cur.gen
	} else {
		st.Driver = p.fallbackDriver()
	}
	return []storage.SlotStatus{st}
}

func (p *Proxy) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if p.quiescing.Load() || p.closed.Load() {
		return storage.PreparedTopology{}, objectstore.ErrUnavailable
	}
	ep, ok := top.ResolveRole(storage.RoleBlob)
	targetCfg, storeID, driver, err := p.resolveTarget(ctx, ep, ok)
	if err != nil {
		p.recordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	fp := settingsFingerprint(storeID, driver, targetCfg)
	if cur := p.active.Load(); cur != nil && cur.fingerprint == fp {
		return storage.PreparedTopology{}, nil
	}

	bundle := Build(targetCfg, p.httpClient, p.gate, p.clock, p.random)
	if err := bundle.Open(ctx); err != nil {
		p.recordSwapError(err)
		return storage.PreparedTopology{}, errors.Join(err, bundle.Close())
	}
	if ok {
		if err := bundle.Verify(ctx); err != nil {
			p.recordSwapError(err)
			return storage.PreparedTopology{}, errors.Join(err, bundle.Close())
		}
	}

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			p.swapMu.Lock()
			defer p.swapMu.Unlock()
			if p.quiescing.Load() || p.closed.Load() {
				return
			}
			p.statusMu.Lock()
			p.nextGen++
			genID := p.nextGen
			p.lastSwapError = ""
			p.lastSwapAt = clock.Now(p.clock).UnixMilli()
			p.statusMu.Unlock()

			next := newBlobGen(genID, storeID, driver, fp, bundle)
			prev := p.active.Swap(next)
			committed.Store(true)
			if prev != nil {
				p.scheduleDrain(prev)
			}
		},
		Release: func() {
			if !committed.Load() {
				_ = bundle.Close() // Aborted candidate topology; release warmed bundle cleanly.
			}
		},
	}, nil
}

func (p *Proxy) onTopologyChanged(top storage.Topology) {
	if p.quiescing.Load() || p.closed.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(p.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RoleBlob)
	_ = p.applyTarget(ctx, ep, ok, ok) // Swap failures are recorded in SlotStatus while preserving the active generation.
}

func (p *Proxy) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool, verifyRemote bool) error {
	p.swapMu.Lock()
	defer p.swapMu.Unlock()
	if p.quiescing.Load() || p.closed.Load() {
		return objectstore.ErrUnavailable
	}

	targetCfg, storeID, driver, err := p.resolveTarget(ctx, ep, fromTopology)
	if err != nil {
		p.recordSwapError(err)
		return err
	}
	fp := settingsFingerprint(storeID, driver, targetCfg)
	if cur := p.active.Load(); cur != nil && cur.fingerprint == fp {
		return nil
	}

	bundle := Build(targetCfg, p.httpClient, p.gate, p.clock, p.random)
	if err := bundle.Open(ctx); err != nil {
		p.recordSwapError(err)
		return errors.Join(err, bundle.Close())
	}
	if verifyRemote {
		if err := bundle.Verify(ctx); err != nil {
			p.recordSwapError(err)
			return errors.Join(err, bundle.Close())
		}
	}

	p.statusMu.Lock()
	p.nextGen++
	genID := p.nextGen
	p.lastSwapError = ""
	p.lastSwapAt = clock.Now(p.clock).UnixMilli()
	p.statusMu.Unlock()

	next := newBlobGen(genID, storeID, driver, fp, bundle)
	prev := p.active.Swap(next)
	if prev != nil {
		p.scheduleDrain(prev)
	}
	return nil
}

func (p *Proxy) resolveTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool) (config.Settings, string, string, error) {
	var ov runtimeOverrides
	if p.runtimeCfg != nil {
		loaded, _, err := runtimecfg.Load(ctx, p.runtimeCfg, "objectstorage", runtimeOverrides{})
		if err == nil {
			ov = loaded
		}
	}

	if fromTopology {
		cfg, driver, err := EndpointToSettings(ep, p.baseCfg)
		if err != nil {
			return config.Settings{}, "", "", err
		}
		if cfg.PublicBaseURL == "" && ov.PublicBaseURL != "" {
			cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(ov.PublicBaseURL), "/")
		}
		if cfg.SigningSecret == "" && ov.SigningSecret != "" {
			cfg.SigningSecret = strings.TrimSpace(ov.SigningSecret)
		}
		storeID := ep.ID
		if storeID == "" {
			storeID = driver
		}
		return cfg, storeID, driver, nil
	}

	cfg := p.baseCfg
	if cfg.Driver == "" {
		cfg.Driver = config.DriverLocal
	}
	if cfg.Driver == config.DriverLocal && strings.TrimSpace(cfg.LocalRoot) == "" {
		cfg.LocalRoot = config.DefaultLocalRoot
	}
	if cfg.PublicBaseURL == "" && ov.PublicBaseURL != "" {
		cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(ov.PublicBaseURL), "/")
	}
	if cfg.SigningSecret == "" && ov.SigningSecret != "" {
		cfg.SigningSecret = strings.TrimSpace(ov.SigningSecret)
	}
	storeID := defaultLocalStoreID
	if isS3Driver(cfg.Driver) {
		storeID = envStoreID
	}
	return cfg, storeID, cfg.Driver, nil
}

// EndpointToSettings maps a storage.Endpoint for RoleBlob to objectstorage config.Settings.
func EndpointToSettings(ep storage.Endpoint, base config.Settings) (config.Settings, string, error) {
	driver := strings.ToLower(strings.TrimSpace(ep.Driver))
	if driver == "" {
		driver = config.DriverLocal
	}
	cfg := base
	switch driver {
	case "local", "fs", "filesystem":
		cfg.Driver = config.DriverLocal
		root := firstNonEmpty(ep.Path, ep.Options["root"], ep.Options["localRoot"], ep.Options["local_root"], base.LocalRoot, config.DefaultLocalRoot)
		cfg.LocalRoot = filepath.Clean(root)
		cfg.PublicBaseURL = strings.TrimRight(firstNonEmpty(ep.Options["publicBaseUrl"], ep.Options["public_base_url"], ep.URI, base.PublicBaseURL), "/")
		cfg.SigningSecret = firstNonEmpty(ep.Password, ep.Options["signingSecret"], ep.Options["signing_secret"], base.SigningSecret)
		return cfg, config.DriverLocal, nil
	case config.DriverS3, config.DriverR2, config.DriverMinIO:
		cfg.Driver = driver
		cfg.Endpoint = firstNonEmpty(ep.URI, ep.Options["endpoint"], base.Endpoint)
		cfg.Bucket = firstNonEmpty(ep.Database, ep.Options["bucket"], base.Bucket)
		cfg.Region = firstNonEmpty(ep.Options["region"], base.Region)
		if cfg.Region == "" && driver == config.DriverR2 {
			cfg.Region = "auto"
		}
		cfg.AccessKeyID = firstNonEmpty(ep.Username, ep.Options["accessKeyId"], ep.Options["access_key_id"], base.AccessKeyID)
		cfg.SecretAccessKey = firstNonEmpty(ep.Password, ep.Options["secretAccessKey"], ep.Options["secret_access_key"], base.SecretAccessKey)
		if rawPS := firstNonEmpty(ep.Options["pathStyle"], ep.Options["path_style"]); rawPS != "" {
			parsed, err := strconv.ParseBool(rawPS)
			if err != nil {
				return config.Settings{}, "", fmt.Errorf("invalid blob pathStyle option %q: %w", rawPS, err)
			}
			cfg.PathStyle = parsed
		} else if driver == config.DriverMinIO {
			cfg.PathStyle = true
		}
		return cfg, driver, nil
	default:
		return config.Settings{}, "", fmt.Errorf("unsupported blob storage driver %q", ep.Driver)
	}
}

func settingsFingerprint(storeID, driver string, cfg config.Settings) string {
	return strings.Join([]string{
		storeID,
		driver,
		cfg.Driver,
		cfg.Endpoint,
		cfg.Bucket,
		cfg.Region,
		cfg.AccessKeyID,
		cfg.SecretAccessKey,
		strconv.FormatBool(cfg.PathStyle),
		cfg.LocalRoot,
		cfg.PublicBaseURL,
		cfg.SigningSecret,
	}, "\x00")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func (p *Proxy) scheduleDrain(old *blobGen) {
	old.startDrain()
	if old.refs.Load() == 0 {
		_ = old.closeBundle() // Drained generation has zero active callers; close immediately.
		return
	}
	p.statusMu.Lock()
	p.draining[old.gen] = old
	p.statusMu.Unlock()

	p.drainWG.Add(1)
	go func() {
		defer p.drainWG.Done()
		timer := time.NewTimer(defaultDrainTimeout)
		defer timer.Stop()
		select {
		case <-old.doneCh:
		case <-p.stopCh:
		case <-timer.C:
		}
		_ = old.closeBundle() // Generation drain settled or timed out; release underlying root/client.
		p.statusMu.Lock()
		delete(p.draining, old.gen)
		p.statusMu.Unlock()
	}()
}

func (p *Proxy) snapshotGenerationsLocked() []*blobGen {
	var gens []*blobGen
	if cur := p.active.Load(); cur != nil {
		gens = append(gens, cur)
	}
	p.statusMu.RLock()
	for _, g := range p.draining {
		gens = append(gens, g)
	}
	p.statusMu.RUnlock()
	return gens
}

func (p *Proxy) waitDrainWorkers(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		p.drainWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Proxy) unsubscribe() {
	p.unsubMu.Lock()
	fn := p.unsub
	p.unsub = nil
	p.unsubMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (p *Proxy) recordSwapError(err error) {
	p.statusMu.Lock()
	p.lastSwapError = err.Error()
	p.lastSwapAt = clock.Now(p.clock).UnixMilli()
	p.statusMu.Unlock()
}

func (p *Proxy) fallbackDriver() string {
	if p.baseCfg.Driver != "" {
		return p.baseCfg.Driver
	}
	return config.DriverLocal
}

func (p *Proxy) acquire() (*blobGen, error) {
	for {
		if p.closed.Load() {
			return nil, objectstore.ErrUnavailable
		}
		g := p.active.Load()
		if g == nil {
			return nil, objectstore.ErrUnavailable
		}
		if g.acquire() {
			return g, nil
		}
		runtime.Gosched()
	}
}

type refReadCloser struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (r *refReadCloser) Close() error {
	err := r.ReadCloser.Close()
	r.once.Do(r.release)
	return err
}

type storeView struct{ p *Proxy }

func (v storeView) DriverName() string {
	if g := v.p.active.Load(); g != nil && g.bundle != nil {
		return g.bundle.Store.DriverName()
	}
	return v.p.fallbackDriver()
}

func (v storeView) PutObject(ctx context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	defer g.release()
	return g.bundle.Store.PutObject(ctx, in)
}

func (v storeView) GetObject(ctx context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.GetOutput{}, err
	}
	out, err := g.bundle.Store.GetObject(ctx, in)
	if err != nil {
		g.release()
		return objectstore.GetOutput{}, err
	}
	if out.Body == nil {
		g.release()
		return out, nil
	}
	out.Body = &refReadCloser{ReadCloser: out.Body, release: g.release}
	return out, nil
}

func (v storeView) HeadObject(ctx context.Context, key string) (objectstore.ObjectInfo, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	defer g.release()
	return g.bundle.Store.HeadObject(ctx, key)
}

func (v storeView) DeleteObject(ctx context.Context, key string) error {
	g, err := v.p.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.bundle.Store.DeleteObject(ctx, key)
}

func (v storeView) ListPrefix(ctx context.Context, prefix string, maxKeys int, continuationToken string) (objectstore.ListOutput, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.ListOutput{}, err
	}
	defer g.release()
	return g.bundle.Store.ListPrefix(ctx, prefix, maxKeys, continuationToken)
}

func (v storeView) PresignPut(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	defer g.release()
	return g.bundle.Store.PresignPut(ctx, in)
}

func (v storeView) PresignGet(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	defer g.release()
	return g.bundle.Store.PresignGet(ctx, in)
}

func (v storeView) InitMultipart(ctx context.Context, key, contentType string) (objectstore.MultipartInit, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.MultipartInit{}, err
	}
	defer g.release()
	return g.bundle.Store.InitMultipart(ctx, key, contentType)
}

func (v storeView) PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32, expires time.Duration) (objectstore.PresignGrant, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	defer g.release()
	return g.bundle.Store.PresignUploadPart(ctx, key, uploadID, partNumber, expires)
}

func (v storeView) CompleteMultipart(ctx context.Context, key, uploadID string, parts []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	g, err := v.p.acquire()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	defer g.release()
	return g.bundle.Store.CompleteMultipart(ctx, key, uploadID, parts)
}

func (v storeView) AbortMultipart(ctx context.Context, key, uploadID string) error {
	g, err := v.p.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.bundle.Store.AbortMultipart(ctx, key, uploadID)
}

type tokenView struct{ p *Proxy }

func (v tokenView) VerifyToken(token string, now time.Time) (LocalTokenClaims, error) {
	g, err := v.p.acquire()
	if err != nil {
		return LocalTokenClaims{}, err
	}
	defer g.release()
	return g.bundle.LocalTokens.VerifyToken(token, now)
}

func (v tokenView) VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (string, int64, error) {
	g, err := v.p.acquire()
	if err != nil {
		return "", 0, err
	}
	defer g.release()
	return g.bundle.LocalTokens.VerifyAndWriteUpload(ctx, token, r, size)
}

func (v tokenView) VerifyDownload(token string) (string, string, string, error) {
	g, err := v.p.acquire()
	if err != nil {
		return "", "", "", err
	}
	defer g.release()
	return g.bundle.LocalTokens.VerifyDownload(token)
}

func (v tokenView) PutMultipartPart(ctx context.Context, key, uploadID string, partNumber int32, r io.Reader) (string, error) {
	g, err := v.p.acquire()
	if err != nil {
		return "", err
	}
	defer g.release()
	return g.bundle.LocalTokens.PutMultipartPart(ctx, key, uploadID, partNumber, r)
}

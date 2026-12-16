package factory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
)

const (
	defaultSwapTimeout       = 15 * time.Second
	defaultDrainTimeout      = 30 * time.Second
	defaultLocalStoreID      = "local-default"
	envStoreID               = "env-objectstorage"
	maxLazyBackfillBytes     = 32 << 20 // 32 MiB inline lazy backfill cap
)

type blobPoolBundle struct {
	primary  *Bundle
	fallback *Bundle            // migration dual-read fallback source
	cold     *Bundle            // cold-tier archive fallback store
	domains  map[string]*Bundle // per-domain overrides from Bindings.DomainBlobs
}

func (b *blobPoolBundle) close(context.Context) error {
	if b == nil {
		return nil
	}
	var errs []error
	if b.primary != nil {
		errs = append(errs, b.primary.Close())
	}
	if b.fallback != nil {
		errs = append(errs, b.fallback.Close())
	}
	if b.cold != nil {
		errs = append(errs, b.cold.Close())
	}
	for _, k := range slices.Sorted(maps.Keys(b.domains)) {
		if db := b.domains[k]; db != nil {
			errs = append(errs, db.Close())
		}
	}
	return errors.Join(errs...)
}

// bundleForKey resolves any matching per-domain override bundle from Bindings.DomainBlobs
// based on the object key's purpose/domain prefix, falling back cleanly to b.primary.
func (b *blobPoolBundle) bundleForKey(key string) *Bundle {
	if b == nil {
		return nil
	}
	if len(b.domains) == 0 || key == "" {
		return b.primary
	}
	for _, candidate := range domainCandidatesForObjectKey(key) {
		if db := b.domains[candidate]; db != nil {
			return db
		}
	}
	return b.primary
}

func domainCandidatesForObjectKey(key string) []string {
	prefix := key
	if slash := strings.IndexByte(prefix, '/'); slash > 0 {
		prefix = prefix[:slash]
	}
	// Strip trailing "-<owner>" or timestamp segments from purpose-prefixed asset keys.
	purpose := prefix
	for _, known := range []string{
		"profile-banner", "video-cover", "video-stream", "subtitle-file", "group-cover",
		"favorite-cover", "circle-icon", "circle-banner", "circle-image", "topic-cover",
		"banner-image", "watermark-image", "moment-image", "moment-live-video",
		"article-cover", "article-image", "comment-image", "collection-cover",
		"illustration-image", "manga-page", "photo-original", "qa-image", "wiki-image",
		"poll-image", "form-attachment", "form-export", "commerce-cover", "commerce-asset",
		"merch-image", "promo-creative", "data-export", "studio-report", "appeal-evidence",
		"copyright-evidence", "audit-archives", "avatar", "backups",
	} {
		if prefix == known || strings.HasPrefix(prefix, known+"-") {
			purpose = known
			break
		}
	}
	candidates := []string{purpose, "domains." + purpose}
	switch purpose {
	case "avatar", "profile-banner":
		candidates = append(candidates, "profiles", "domains.profiles", "identity")
	case "video-cover", "video-stream", "subtitle-file":
		candidates = append(candidates, "videos", "domains.videos", "video")
	case "group-cover":
		candidates = append(candidates, "groups", "domains.groups", "community")
	case "circle-icon", "circle-banner", "circle-image":
		candidates = append(candidates, "circles", "domains.circles", "community")
	case "moment-image", "moment-live-video":
		candidates = append(candidates, "moments", "domains.moments", "community")
	case "article-cover", "article-image":
		candidates = append(candidates, "articles", "domains.articles", "content")
	case "illustration-image", "manga-page", "photo-original":
		candidates = append(candidates, "creative", "domains.illustrations")
	case "commerce-cover", "commerce-asset", "merch-image", "promo-creative":
		candidates = append(candidates, "commerce")
	case "audit-archives":
		candidates = append(candidates, "audit", "auditstore", "system.auditstore")
	}
	return candidates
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
	Logger     *slog.Logger
	Topology   storage.Router
	RuntimeCfg runtimecfg.Reader
}

// Proxy manages dynamic topology-driven hot-swapping and tiered/dual-read StoragePool
// routing for RoleBlob via contracts/infra/pool.EpochPool.
type Proxy struct {
	baseCfg    config.Settings
	httpClient *http.Client
	gate       dependency.Gate
	clock      clock.Source
	random     io.Reader
	logger     *slog.Logger
	topology   storage.Router
	runtimeCfg runtimecfg.Reader

	pool *pool.EpochPool[*blobPoolBundle]

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()
}

// NewProxy constructs a hot-swappable blob proxy without performing I/O or spawning goroutines.
func NewProxy(opts ProxyOptions) *Proxy {
	swapCtx, swapCancel := context.WithCancel(context.Background())
	var nowFn func() time.Time
	if opts.Clock != nil {
		nowFn = opts.Clock.Now
	}
	return &Proxy{
		baseCfg:    opts.Settings,
		httpClient: opts.HTTP,
		gate:       opts.Gate,
		clock:      opts.Clock,
		random:     opts.Random,
		logger:     opts.Logger,
		topology:   opts.Topology,
		runtimeCfg: opts.RuntimeCfg,
		pool: pool.New[*blobPoolBundle](pool.Options{
			Slot:         storage.RoleBlob,
			Scope:        "objectstorage",
			DrainTimeout: defaultDrainTimeout,
			Now:          nowFn,
		}),
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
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

func resolveBlobPoolFromTopology(top storage.Topology) (storage.ResolvedPool, bool) {
	if rp, ok := top.ResolveRolePool(storage.RoleBlob); ok {
		return rp, true
	}
	if ep, ok := top.ResolveRole(storage.RoleBlob); ok {
		return storage.ResolvedPool{PoolID: ep.ID, Primary: ep}, true
	}
	return storage.ResolvedPool{}, false
}

// Open activates the initial blob adapter from storage.topology (or zero-config local default)
// and subscribes to live topology updates.
func (p *Proxy) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.pool.Quiescing() {
		return objectstore.ErrUnavailable
	}

	var (
		top          storage.Topology
		rp           storage.ResolvedPool
		hasTop       bool
		verifyRemote bool
		unsub        func()
	)
	if p.topology != nil {
		if pr, ok := p.topology.(storage.PreparingRouter); ok {
			t, u, err := pr.SubscribePrepare(p.prepareTopology)
			if err != nil {
				return err
			}
			top = t
			unsub = u
			rp, hasTop = resolveBlobPoolFromTopology(top)
			verifyRemote = hasTop
		} else {
			top = p.topology.Snapshot()
			rp, hasTop = resolveBlobPoolFromTopology(top)
			verifyRemote = hasTop
		}
	}
	if err := p.applyTargetPool(ctx, top, rp, hasTop, verifyRemote); err != nil {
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
		if p.pool.Quiescing() {
			p.unsubMu.Unlock()
			unsub()
		} else {
			p.unsub = unsub
			p.unsubMu.Unlock()
		}
	}
	return nil
}

// Quiesce unsubscribes from topology updates, stops new admission, and waits for in-flight streams to drain.
func (p *Proxy) Quiesce(ctx context.Context) error {
	p.unsubscribe()
	p.swapCancel()
	return p.pool.Quiesce(ctx)
}

// Close ensures quiescence and closes every active and draining adapter cleanly.
func (p *Proxy) Close(ctx context.Context) error {
	p.unsubscribe()
	p.swapCancel()
	return p.pool.Close(ctx)
}

// SlotStatuses reports live active generation and draining diagnostics for RoleBlob.
func (p *Proxy) SlotStatuses() []storage.SlotStatus {
	return []storage.SlotStatus{p.pool.Status(p.fallbackDriver())}
}

func (p *Proxy) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if p.pool.Quiescing() {
		return storage.PreparedTopology{}, objectstore.ErrUnavailable
	}
	rp, ok := resolveBlobPoolFromTopology(top)
	poolBundle, storeID, driver, fp, err := p.warmPoolBundle(ctx, top, rp, ok, ok)
	if err != nil {
		if errors.Is(err, errSameBlobFingerprint) {
			return storage.PreparedTopology{}, nil
		}
		p.pool.RecordSwapError(err)
		return storage.PreparedTopology{}, err
	}

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			p.swapMu.Lock()
			defer p.swapMu.Unlock()
			if p.pool.Quiescing() {
				return
			}
			if _, swapErr := p.pool.Swap(storeID, driver, fp, poolBundle, poolBundle.close); swapErr == nil {
				committed.Store(true)
			}
		},
		Release: func() {
			if !committed.Load() {
				_ = poolBundle.close(context.Background()) // Candidate pool was never swapped into active admission.
			}
		},
	}, nil
}

var errSameBlobFingerprint = errors.New("same blob fingerprint")

func (p *Proxy) onTopologyChanged(top storage.Topology) {
	if p.pool.Quiescing() {
		return
	}
	ctx, cancel := context.WithTimeout(p.swapCtx, defaultSwapTimeout)
	defer cancel()
	rp, ok := resolveBlobPoolFromTopology(top)
	_ = p.applyTargetPool(ctx, top, rp, ok, ok)
}

func (p *Proxy) applyTargetPool(ctx context.Context, top storage.Topology, rp storage.ResolvedPool, fromTopology bool, verifyRemote bool) error {
	p.swapMu.Lock()
	defer p.swapMu.Unlock()
	if p.pool.Quiescing() {
		return objectstore.ErrUnavailable
	}

	poolBundle, storeID, driver, fp, err := p.warmPoolBundle(ctx, top, rp, fromTopology, verifyRemote)
	if err != nil {
		if errors.Is(err, errSameBlobFingerprint) {
			return nil
		}
		p.pool.RecordSwapError(err)
		return err
	}
	_, err = p.pool.Swap(storeID, driver, fp, poolBundle, poolBundle.close)
	return err
}

func (p *Proxy) warmPoolBundle(ctx context.Context, top storage.Topology, rp storage.ResolvedPool, fromTopology bool, verifyRemote bool) (*blobPoolBundle, string, string, string, error) {
	primCfg, storeID, driver, err := p.resolveTarget(ctx, rp.Primary, fromTopology)
	if err != nil {
		return nil, "", "", "", err
	}
	fpParts := []string{settingsFingerprint(storeID, driver, primCfg)}

	var fbCfg *config.Settings
	var fbStoreID string
	fbEP := rp.FallbackRead
	if fromTopology && fbEP == nil {
		prevID := strings.TrimSpace(p.pool.Status("").StoreID)
		if prevID != "" && prevID != storeID {
			if prevEP, stillExists := top.Stores[prevID]; stillExists && prevEP.Kind == storage.KindBlob {
				cp := prevEP.Clone()
				fbEP = &cp
			}
		}
	}
	if fromTopology && fbEP != nil {
		cfg, fbDrv, fbErr := p.resolveEndpointOnly(ctx, *fbEP)
		if fbErr != nil {
			return nil, "", "", "", fbErr
		}
		fbCfg = &cfg
		fbStoreID = fbEP.ID
		fpParts = append(fpParts, "fb:"+settingsFingerprint(fbEP.ID, fbDrv, cfg))
	}
	var coldCfg *config.Settings
	var coldStoreID string
	if fromTopology && rp.ColdStore != nil {
		cfg, cDrv, cErr := p.resolveEndpointOnly(ctx, *rp.ColdStore)
		if cErr != nil {
			return nil, "", "", "", cErr
		}
		coldCfg = &cfg
		coldStoreID = rp.ColdStore.ID
		fpParts = append(fpParts, "cold:"+settingsFingerprint(rp.ColdStore.ID, cDrv, cfg))
	}

	type domainTarget struct {
		domain string
		id     string
		drv    string
		cfg    config.Settings
	}
	var domainTargets []domainTarget
	if fromTopology && len(top.Bindings.DomainBlobs) > 0 {
		for _, dom := range slices.Sorted(maps.Keys(top.Bindings.DomainBlobs)) {
			targetID := strings.TrimSpace(top.Bindings.DomainBlobs[dom])
			if targetID == "" {
				continue
			}
			domRP, ok := top.ResolvePool(targetID)
			if !ok {
				continue
			}
			cfg, dDrv, dErr := p.resolveEndpointOnly(ctx, domRP.Primary)
			if dErr != nil {
				return nil, "", "", "", dErr
			}
			fpParts = append(fpParts, "dom:"+dom+"="+settingsFingerprint(domRP.Primary.ID, dDrv, cfg))
			domainTargets = append(domainTargets, domainTarget{domain: dom, id: domRP.Primary.ID, drv: dDrv, cfg: cfg})
		}
	}

	fp := strings.Join(fpParts, "\x01")
	if p.pool.MatchesFingerprint(fp) {
		return nil, storeID, driver, fp, errSameBlobFingerprint
	}

	openOne := func(targetStoreID string, cfg config.Settings, verify bool) (*Bundle, error) {
		b := Build(cfg, p.httpClient, p.gate, p.clock, p.random)
		b.AttachQuotaTracker(targetStoreID, cfg.EffectiveSoftQuotaBytes(), p.logger)
		if oErr := b.Open(ctx); oErr != nil {
			return nil, errors.Join(oErr, b.Close())
		}
		if verify {
			if vErr := b.Verify(ctx); vErr != nil {
				return nil, errors.Join(vErr, b.Close())
			}
		}
		return b, nil
	}

	primBundle, err := openOne(storeID, primCfg, verifyRemote)
	if err != nil {
		return nil, "", "", "", err
	}
	res := &blobPoolBundle{primary: primBundle}
	if fbCfg != nil {
		fbBundle, fbErr := openOne(fbStoreID, *fbCfg, verifyRemote)
		if fbErr != nil {
			_ = res.close(context.Background()) // Rollback already opened primary bundle before aborting swap.
			return nil, "", "", "", fbErr
		}
		res.fallback = fbBundle
	}
	if coldCfg != nil {
		cBundle, cErr := openOne(coldStoreID, *coldCfg, verifyRemote)
		if cErr != nil {
			_ = res.close(context.Background()) // Rollback already opened bundles before aborting swap.
			return nil, "", "", "", cErr
		}
		res.cold = cBundle
	}
	if len(domainTargets) > 0 {
		res.domains = make(map[string]*Bundle, len(domainTargets))
		for _, dt := range domainTargets {
			dBundle, dErr := openOne(dt.id, dt.cfg, verifyRemote)
			if dErr != nil {
				_ = res.close(context.Background()) // Rollback opened bundles when a domainBlobs target fails verification.
				return nil, "", "", "", dErr
			}
			res.domains[dt.domain] = dBundle
		}
	}
	return res, storeID, driver, fp, nil
}

func (p *Proxy) resolveEndpointOnly(ctx context.Context, ep storage.Endpoint) (config.Settings, string, error) {
	cfg, drv, err := EndpointToSettings(ep, p.baseCfg)
	if err != nil {
		return config.Settings{}, "", err
	}
	if p.runtimeCfg != nil {
		if ov, _, lErr := runtimecfg.Load(ctx, p.runtimeCfg, "objectstorage", runtimeOverrides{}); lErr == nil {
			if cfg.PublicBaseURL == "" && ov.PublicBaseURL != "" {
				cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(ov.PublicBaseURL), "/")
			}
			if cfg.SigningSecret == "" && ov.SigningSecret != "" {
				cfg.SigningSecret = strings.TrimSpace(ov.SigningSecret)
			}
		}
	}
	return cfg, drv, nil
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
	if ep.Timeout != "" {
		d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout))
		if err != nil || d <= 0 {
			return config.Settings{}, "", fmt.Errorf("invalid blob timeout %q", ep.Timeout)
		}
		cfg.Timeout = d
	}
	if ep.MaxPoolSize > 0 {
		if ep.MaxPoolSize > 4096 {
			cfg.MaxPoolSize = 4096
		} else {
			cfg.MaxPoolSize = int(ep.MaxPoolSize)
		}
	}
	if rawQuota := firstNonEmpty(ep.Options["softQuotaGb"], ep.Options["soft_quota_gb"]); rawQuota != "" {
		if parsed, err := strconv.ParseInt(rawQuota, 10, 64); err == nil && parsed >= 0 {
			cfg.SoftQuotaGB = parsed
		}
	}
	if rawQuotaBytes := firstNonEmpty(ep.Options["softQuotaBytes"], ep.Options["soft_quota_bytes"]); rawQuotaBytes != "" {
		if parsed, err := strconv.ParseInt(rawQuotaBytes, 10, 64); err == nil && parsed >= 0 {
			cfg.SoftQuotaBytes = parsed
		}
	}

	switch driver {
	case "local", "local_fs", "fs", "filesystem":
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
		cfg.PublicBaseURL = strings.TrimRight(firstNonEmpty(ep.Options["publicBaseUrl"], ep.Options["public_base_url"], base.PublicBaseURL), "/")
		cfg.SigningSecret = firstNonEmpty(ep.Options["signingSecret"], ep.Options["signing_secret"], base.SigningSecret)
		cfg.UploadMode = strings.ToLower(firstNonEmpty(ep.Options["uploadMode"], ep.Options["upload_mode"]))
		cfg.SSE = firstNonEmpty(ep.Options["sse"], ep.Options["serverSideEncryption"])
		cfg.SSEKMSKeyID = firstNonEmpty(ep.Options["sseKmsKeyId"], ep.Options["sse_kms_key_id"])

		if rawAutoCreate := firstNonEmpty(ep.Options["autoCreateBucket"], ep.Options["auto_create_bucket"]); rawAutoCreate != "" {
			if parsed, err := strconv.ParseBool(rawAutoCreate); err == nil {
				cfg.AutoCreateBucket = parsed
			}
		}

		rawPS := firstNonEmpty(ep.Options["pathStyle"], ep.Options["path_style"])
		if rawPS != "" && !strings.EqualFold(rawPS, "auto") {
			parsed, err := strconv.ParseBool(rawPS)
			if err != nil {
				return config.Settings{}, "", fmt.Errorf("invalid blob pathStyle option %q: %w", rawPS, err)
			}
			cfg.PathStyle = parsed
			cfg.PathStyleExplicit = true
		} else {
			cfg.PathStyle = config.ShouldDefaultPathStyle(driver, cfg.Endpoint)
			cfg.PathStyleExplicit = false
		}

		var hostForSNI string
		isHTTPS := strings.HasPrefix(strings.ToLower(cfg.Endpoint), "https://") || cfg.Endpoint == ""
		if cfg.Endpoint != "" {
			if u, err := url.Parse(cfg.Endpoint); err == nil {
				hostForSNI = u.Host
			}
		}
		tlsCfg, tlsMode, tlsErr := storage.BuildClientTLSConfig(ep, hostForSNI, isHTTPS)
		if tlsErr != nil {
			return config.Settings{}, "", tlsErr
		}
		cfg.TLSConfig = tlsCfg
		h := sha256.Sum256([]byte(string(tlsMode) + "\x00" + ep.TLSCA + "\x00" + ep.TLSCert + "\x00" + ep.TLSKey))
		cfg.TLSFingerprint = hex.EncodeToString(h[:8])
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
		strconv.FormatBool(cfg.AutoCreateBucket),
		cfg.UploadMode,
		cfg.SSE,
		cfg.SSEKMSKeyID,
		cfg.LocalRoot,
		cfg.PublicBaseURL,
		cfg.SigningSecret,
		cfg.Timeout.String(),
		strconv.Itoa(cfg.MaxPoolSize),
		strconv.FormatInt(cfg.EffectiveSoftQuotaBytes(), 10),
		cfg.TLSFingerprint,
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

func (p *Proxy) unsubscribe() {
	p.unsubMu.Lock()
	fn := p.unsub
	p.unsub = nil
	p.unsubMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (p *Proxy) fallbackDriver() string {
	if p.baseCfg.Driver != "" {
		return p.baseCfg.Driver
	}
	return config.DriverLocal
}

func (p *Proxy) acquire() (*pool.PinnedLease[*blobPoolBundle], error) {
	lease, err := p.pool.Acquire()
	if err != nil {
		return nil, objectstore.ErrUnavailable
	}
	return lease, nil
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

var (
	_ objectstore.BatchPartPresigner  = storeView{}
	_ objectstore.MultipartPartLister = storeView{}
	_ objectstore.TransportInspector  = storeView{}
	_ storage.BlobQuotaReporter       = storeView{}
)

func (v storeView) BlobQuotaStatuses() []storage.BlobQuotaStatus {
	b, _, ok := v.p.pool.Peek()
	if !ok || b == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []storage.BlobQuotaStatus
	collect := func(bundle *Bundle) {
		if bundle == nil {
			return
		}
		if st, has := bundle.QuotaStatus(); has && st.StoreID != "" && !seen[st.StoreID] {
			seen[st.StoreID] = true
			out = append(out, st)
		}
	}
	collect(b.primary)
	for _, dom := range slices.Sorted(maps.Keys(b.domains)) {
		collect(b.domains[dom])
	}
	collect(b.fallback)
	collect(b.cold)
	return out
}

func (v storeView) ConfiguredTransportMode() string {
	if b, _, ok := v.p.pool.Peek(); ok && b != nil && b.primary != nil {
		if ti, ok := b.primary.Store.(objectstore.TransportInspector); ok {
			return ti.ConfiguredTransportMode()
		}
	}
	return ""
}

func (v storeView) RawEndpointURL() string {
	if b, _, ok := v.p.pool.Peek(); ok && b != nil && b.primary != nil {
		if ti, ok := b.primary.Store.(objectstore.TransportInspector); ok {
			return ti.RawEndpointURL()
		}
	}
	return ""
}

func (v storeView) DriverName() string {
	if b, _, ok := v.p.pool.Peek(); ok && b != nil && b.primary != nil {
		return b.primary.Store.DriverName()
	}
	return v.p.fallbackDriver()
}

func (v storeView) PutObject(ctx context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(in.Key).Store.PutObject(ctx, in)
}

func (v storeView) GetObject(ctx context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.GetOutput{}, err
	}
	b := lease.Value()
	target := b.bundleForKey(in.Key)
	out, err := target.Store.GetObject(ctx, in)
	if err == nil {
		if out.Body == nil {
			lease.Release()
			return out, nil
		}
		out.Body = &refReadCloser{ReadCloser: out.Body, release: lease.Release}
		return out, nil
	}
	// Transparent dual-read fallback (default primary when domain override was added later, migration source, or cold tier).
	if errors.Is(err, objectstore.ErrNotFound) {
		var altPrimary *Bundle
		if target != b.primary {
			altPrimary = b.primary
		}
		for _, candidate := range []struct {
			bundle   *Bundle
			backfill bool
		}{
			{bundle: altPrimary, backfill: false},
			{bundle: b.fallback, backfill: in.Start == nil && in.End == nil},
			{bundle: b.cold, backfill: false},
		} {
			if candidate.bundle == nil {
				continue
			}
			fbOut, fbErr := candidate.bundle.Store.GetObject(ctx, in)
			if fbErr == nil {
				if candidate.backfill && fbOut.Body != nil && fbOut.ContentLength > 0 && fbOut.ContentLength <= maxLazyBackfillBytes {
					rawBytes, readErr := io.ReadAll(io.LimitReader(fbOut.Body, maxLazyBackfillBytes+1))
					_ = fbOut.Body.Close() // Stream payload was read into memory for lazy backfill and response replay.
					if readErr == nil && int64(len(rawBytes)) <= maxLazyBackfillBytes {
						_, _ = target.Store.PutObject(ctx, objectstore.PutInput{
							Key:         in.Key,
							Body:        bytes.NewReader(rawBytes),
							Size:        int64(len(rawBytes)),
							ContentType: fbOut.Info.ContentType,
						})
						lease.Release()
						fbOut.Body = io.NopCloser(bytes.NewReader(rawBytes))
						return fbOut, nil
					}
				}
				if fbOut.Body == nil {
					lease.Release()
					return fbOut, nil
				}
				fbOut.Body = &refReadCloser{ReadCloser: fbOut.Body, release: lease.Release}
				return fbOut, nil
			}
		}
	}
	lease.Release()
	return objectstore.GetOutput{}, err
}

func (v storeView) HeadObject(ctx context.Context, key string) (objectstore.ObjectInfo, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	defer lease.Release()
	b := lease.Value()
	target := b.bundleForKey(key)
	info, err := target.Store.HeadObject(ctx, key)
	if err == nil || !errors.Is(err, objectstore.ErrNotFound) {
		return info, err
	}
	if target != b.primary && b.primary != nil {
		if pInfo, pErr := b.primary.Store.HeadObject(ctx, key); pErr == nil {
			return pInfo, nil
		}
	}
	if b.fallback != nil {
		if fbInfo, fbErr := b.fallback.Store.HeadObject(ctx, key); fbErr == nil {
			return fbInfo, nil
		}
	}
	if b.cold != nil {
		if cInfo, cErr := b.cold.Store.HeadObject(ctx, key); cErr == nil {
			return cInfo, nil
		}
	}
	return info, err
}

func (v storeView) DeleteObject(ctx context.Context, key string) error {
	lease, err := v.p.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	b := lease.Value()
	target := b.bundleForKey(key)
	err = target.Store.DeleteObject(ctx, key)
	if target != b.primary && b.primary != nil {
		_ = b.primary.Store.DeleteObject(ctx, key)
	}
	if b.fallback != nil {
		_ = b.fallback.Store.DeleteObject(ctx, key)
	}
	if b.cold != nil {
		_ = b.cold.Store.DeleteObject(ctx, key)
	}
	return err
}

func (v storeView) ListPrefix(ctx context.Context, prefix string, maxKeys int, continuationToken string) (objectstore.ListOutput, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.ListOutput{}, err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(prefix).Store.ListPrefix(ctx, prefix, maxKeys, continuationToken)
}

func (v storeView) PresignPut(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(in.Key).Store.PresignPut(ctx, in)
}

func (v storeView) PresignGet(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(in.Key).Store.PresignGet(ctx, in)
}

func (v storeView) InitMultipart(ctx context.Context, key, contentType string) (objectstore.MultipartInit, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.MultipartInit{}, err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(key).Store.InitMultipart(ctx, key, contentType)
}

func (v storeView) PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32, expires time.Duration) (objectstore.PresignGrant, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(key).Store.PresignUploadPart(ctx, key, uploadID, partNumber, expires)
}

func (v storeView) PresignUploadPartsBatch(ctx context.Context, key, uploadID string, partNumbers []int32, expires time.Duration) (map[int32]objectstore.PresignGrant, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	return objectstore.PresignPartsBatch(ctx, lease.Value().bundleForKey(key).Store, key, uploadID, partNumbers, expires)
}

func (v storeView) CompleteMultipart(ctx context.Context, key, uploadID string, parts []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(key).Store.CompleteMultipart(ctx, key, uploadID, parts)
}

func (v storeView) AbortMultipart(ctx context.Context, key, uploadID string) error {
	lease, err := v.p.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(key).Store.AbortMultipart(ctx, key, uploadID)
}

func (v storeView) ListMultipartParts(ctx context.Context, key, uploadID string) ([]objectstore.UploadedPart, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	target := lease.Value().bundleForKey(key).Store
	if lister, ok := target.(objectstore.MultipartPartLister); ok {
		return lister.ListMultipartParts(ctx, key, uploadID)
	}
	return []objectstore.UploadedPart{}, nil
}

type tokenView struct{ p *Proxy }

func (b *blobPoolBundle) allTokenBundles() []*Bundle {
	if b == nil {
		return nil
	}
	out := make([]*Bundle, 0, 1+len(b.domains)+1)
	if b.primary != nil {
		out = append(out, b.primary)
	}
	for _, k := range slices.Sorted(maps.Keys(b.domains)) {
		if db := b.domains[k]; db != nil && db != b.primary {
			out = append(out, db)
		}
	}
	if b.fallback != nil && b.fallback != b.primary {
		out = append(out, b.fallback)
	}
	return out
}

func (v tokenView) VerifyToken(token string, now time.Time) (LocalTokenClaims, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return LocalTokenClaims{}, err
	}
	defer lease.Release()
	var lastErr error
	for _, bundle := range lease.Value().allTokenBundles() {
		claims, cErr := bundle.LocalTokens.VerifyToken(token, now)
		if cErr == nil {
			return claims, nil
		}
		lastErr = cErr
	}
	if lastErr != nil {
		return LocalTokenClaims{}, lastErr
	}
	return LocalTokenClaims{}, objectstore.ErrUnavailable
}

func (v tokenView) VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (string, int64, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return "", 0, err
	}
	defer lease.Release()
	now := time.Time{}
	if v.p.clock != nil {
		now = v.p.clock.Now()
	}
	for _, bundle := range lease.Value().allTokenBundles() {
		if _, cErr := bundle.LocalTokens.VerifyToken(token, now); cErr == nil {
			return bundle.LocalTokens.VerifyAndWriteUpload(ctx, token, r, size)
		}
	}
	return lease.Value().primary.LocalTokens.VerifyAndWriteUpload(ctx, token, r, size)
}

func (v tokenView) VerifyDownload(token string) (string, string, string, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return "", "", "", err
	}
	defer lease.Release()
	var lastErr error
	for _, bundle := range lease.Value().allTokenBundles() {
		key, ct, cd, cErr := bundle.LocalTokens.VerifyDownload(token)
		if cErr == nil {
			return key, ct, cd, nil
		}
		lastErr = cErr
	}
	if lastErr != nil {
		return "", "", "", lastErr
	}
	return "", "", "", objectstore.ErrUnavailable
}

func (v tokenView) PutMultipartPart(ctx context.Context, key, uploadID string, partNumber int32, r io.Reader) (string, error) {
	lease, err := v.p.acquire()
	if err != nil {
		return "", err
	}
	defer lease.Release()
	return lease.Value().bundleForKey(key).LocalTokens.PutMultipartPart(ctx, key, uploadID, partNumber, r)
}

package factory

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/localdriver"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/s3driver"
)

type LocalTokenClaims = localdriver.LocalTokenClaims

type LocalTokenHandler interface {
	VerifyToken(token string, now time.Time) (LocalTokenClaims, error)
	VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (etag string, written int64, err error)
	VerifyDownload(token string) (key, contentType, disposition string, err error)
	PutMultipartPart(ctx context.Context, key, uploadID string, partNumber int32, r io.Reader) (etag string, err error)
}

const (
	defaultQuotaCalibrationInterval = 5 * time.Minute
	maxQuotaCalibrationPages        = 20
	quotaCalibrationPageSize        = 500
	maxTrackedObjectKeys            = 32768
	maxTrackedMultipartUploads      = 1024
	maxCalibratingMutationLog       = 4096
)

type keyMutation struct {
	key     string
	deleted bool
	size    int64
}

type quotaTracker struct {
	storeID        string
	softQuotaBytes int64
	usedBytes      atomic.Int64
	warned90       atomic.Bool
	warned100      atomic.Bool
	intervalNs     atomic.Int64
	logger         *slog.Logger

	mu                  sync.Mutex
	knownSizes          map[string]int64
	stagedParts         map[string]map[int32]int64
	calibrating         bool
	calibratingOverflow bool
	calibratingLog      []keyMutation

	reconfigCh  chan struct{}
	calibrateCh chan struct{}

	bgMu     sync.Mutex
	bgCancel context.CancelFunc
	bgDone   chan struct{}
}

func newQuotaTracker(storeID string, softQuotaBytes int64, logger *slog.Logger) *quotaTracker {
	if softQuotaBytes <= 0 {
		return nil
	}
	q := &quotaTracker{
		storeID:        storeID,
		softQuotaBytes: softQuotaBytes,
		logger:         logger,
		knownSizes:     make(map[string]int64),
		stagedParts:    make(map[string]map[int32]int64),
		reconfigCh:     make(chan struct{}, 1),
		calibrateCh:    make(chan struct{}, 1),
	}
	q.intervalNs.Store(int64(defaultQuotaCalibrationInterval))
	return q
}

func (q *quotaTracker) setCalibrationInterval(d time.Duration) {
	if q == nil || d <= 0 {
		return
	}
	q.intervalNs.Store(int64(d))
	select {
	case q.reconfigCh <- struct{}{}:
	default:
	}
}

func (q *quotaTracker) triggerCalibration() {
	if q == nil {
		return
	}
	select {
	case q.calibrateCh <- struct{}{}:
	default:
	}
}

func (q *quotaTracker) startBackground(st objectstore.Store) {
	if q == nil || st == nil {
		return
	}
	q.bgMu.Lock()
	defer q.bgMu.Unlock()
	if q.bgCancel != nil {
		return
	}
	bgCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	q.bgCancel = cancel
	q.bgDone = done

	go func() {
		defer close(done)
		interval := time.Duration(q.intervalNs.Load())
		if interval <= 0 {
			interval = defaultQuotaCalibrationInterval
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-bgCtx.Done():
				return
			case <-q.reconfigCh:
				next := time.Duration(q.intervalNs.Load())
				if next > 0 {
					ticker.Reset(next)
				}
			case <-q.calibrateCh:
				q.calibrate(bgCtx, st)
			case <-ticker.C:
				q.calibrate(bgCtx, st)
			}
		}
	}()
}

func (q *quotaTracker) stopBackground() {
	if q == nil {
		return
	}
	q.bgMu.Lock()
	cancel := q.bgCancel
	done := q.bgDone
	q.bgCancel = nil
	q.bgDone = nil
	q.bgMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (q *quotaTracker) calibrate(ctx context.Context, st objectstore.Store) {
	if q == nil || st == nil || ctx.Err() != nil {
		return
	}

	q.mu.Lock()
	if q.calibrating {
		q.mu.Unlock()
		return
	}
	q.calibrating = true
	q.calibratingOverflow = false
	q.calibratingLog = q.calibratingLog[:0]
	q.mu.Unlock()

	finishScan := func(scanned map[string]int64, total int64, complete bool) {
		q.mu.Lock()
		overflow := q.calibratingOverflow
		mutations := q.calibratingLog
		q.calibrating = false
		q.calibratingOverflow = false
		q.calibratingLog = nil

		if complete && !overflow {
			for _, m := range mutations {
				prev := scanned[m.key]
				if m.deleted {
					if prev > 0 {
						total -= prev
					}
					delete(scanned, m.key)
					continue
				}
				total += m.size - prev
				if len(scanned) < maxTrackedObjectKeys {
					scanned[m.key] = m.size
				} else if _, exists := scanned[m.key]; exists {
					scanned[m.key] = m.size
				}
			}
			if total < 0 {
				total = 0
			}
			q.knownSizes = scanned
			q.usedBytes.Store(total)
		} else if total > q.usedBytes.Load() {
			// Bounded multi-page partial scan still establishes a lower-bound floor if out-of-band usage grew past 10k objects.
			q.usedBytes.Store(total)
		}
		q.mu.Unlock()
		q.evaluate(ctx, "")
	}

	var total int64
	scanned := make(map[string]int64)
	contToken := ""
	complete := false
	for page := 0; page < maxQuotaCalibrationPages; page++ {
		if ctx.Err() != nil {
			finishScan(nil, 0, false)
			return
		}
		out, err := st.ListPrefix(ctx, "", quotaCalibrationPageSize, contToken)
		if err != nil {
			finishScan(nil, 0, false)
			return
		}
		for _, obj := range out.Objects {
			if obj.Size > 0 {
				total += obj.Size
			}
			if obj.Key != "" && len(scanned) < maxTrackedObjectKeys {
				scanned[obj.Key] = max(obj.Size, 0)
			}
		}
		if !out.Truncated || out.NextContinuationToken == "" {
			complete = true
			break
		}
		contToken = out.NextContinuationToken
	}
	finishScan(scanned, total, complete)
}

func (q *quotaTracker) recordWrite(ctx context.Context, key string, newSize int64) {
	if q == nil {
		return
	}
	if newSize < 0 {
		newSize = 0
	}
	var delta int64
	q.mu.Lock()
	prevSize := q.knownSizes[key]
	delta = newSize - prevSize
	if key != "" {
		if _, exists := q.knownSizes[key]; exists || len(q.knownSizes) < maxTrackedObjectKeys {
			q.knownSizes[key] = newSize
		}
		if q.calibrating {
			if len(q.calibratingLog) < maxCalibratingMutationLog {
				q.calibratingLog = append(q.calibratingLog, keyMutation{key: key, size: newSize})
			} else {
				q.calibratingOverflow = true
			}
		}
	}
	q.mu.Unlock()

	if delta != 0 {
		q.add(ctx, delta, key)
	}
}

func (q *quotaTracker) recordDelete(ctx context.Context, key string) {
	if q == nil || key == "" {
		return
	}
	q.mu.Lock()
	prevSize, known := q.knownSizes[key]
	delete(q.knownSizes, key)
	if q.calibrating {
		if len(q.calibratingLog) < maxCalibratingMutationLog {
			q.calibratingLog = append(q.calibratingLog, keyMutation{key: key, deleted: true})
		} else {
			q.calibratingOverflow = true
		}
	}
	q.mu.Unlock()

	if known {
		if prevSize > 0 {
			q.add(ctx, -prevSize, key)
		}
		return
	}
	q.triggerCalibration()
}

func (q *quotaTracker) recordMultipartPart(uploadID string, partNumber int32, size int64) {
	if q == nil || uploadID == "" || partNumber < 1 || size < 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	parts, ok := q.stagedParts[uploadID]
	if !ok {
		if len(q.stagedParts) >= maxTrackedMultipartUploads {
			for evictID := range q.stagedParts {
				delete(q.stagedParts, evictID)
				break
			}
		}
		parts = make(map[int32]int64)
		q.stagedParts[uploadID] = parts
	}
	parts[partNumber] = size
}

func (q *quotaTracker) consumeMultipartSize(uploadID string, completed []objectstore.CompletedPart) (int64, bool) {
	if q == nil || uploadID == "" {
		return 0, false
	}
	q.mu.Lock()
	parts, ok := q.stagedParts[uploadID]
	delete(q.stagedParts, uploadID)
	q.mu.Unlock()
	if !ok || len(completed) == 0 {
		return 0, false
	}
	var total int64
	for _, cp := range completed {
		sz, partKnown := parts[cp.PartNumber]
		if !partKnown {
			return 0, false
		}
		total += sz
	}
	return total, true
}

func (q *quotaTracker) discardMultipart(uploadID string) {
	if q == nil || uploadID == "" {
		return
	}
	q.mu.Lock()
	delete(q.stagedParts, uploadID)
	q.mu.Unlock()
}

func (q *quotaTracker) add(ctx context.Context, delta int64, key string) {
	if q == nil || delta == 0 {
		return
	}
	for {
		cur := q.usedBytes.Load()
		next := cur + delta
		if next < 0 {
			next = 0
		}
		if q.usedBytes.CompareAndSwap(cur, next) {
			break
		}
	}
	q.evaluate(ctx, key)
}

func (q *quotaTracker) evaluate(ctx context.Context, key string) {
	if q == nil || q.softQuotaBytes <= 0 {
		return
	}
	used := q.usedBytes.Load()
	pct := float64(used) * 100.0 / float64(q.softQuotaBytes)
	if pct < 90.0 {
		q.warned90.Store(false)
		q.warned100.Store(false)
		return
	}
	log := q.logger
	if log == nil {
		log = slog.Default()
	}
	if used >= q.softQuotaBytes {
		if q.warned100.CompareAndSwap(false, true) {
			log.WarnContext(ctx, "object storage pool soft quota exceeded",
				"storeId", q.storeID,
				"usedBytes", used,
				"softQuotaBytes", q.softQuotaBytes,
				"usedPct", pct,
				"key", key,
			)
		}
		return
	}
	q.warned100.Store(false)
	if q.warned90.CompareAndSwap(false, true) {
		log.WarnContext(ctx, "object storage pool approaching soft quota",
			"storeId", q.storeID,
			"usedBytes", used,
			"softQuotaBytes", q.softQuotaBytes,
			"usedPct", pct,
			"key", key,
		)
	}
}

func (q *quotaTracker) status() (storage.BlobQuotaStatus, bool) {
	if q == nil || q.softQuotaBytes <= 0 {
		return storage.BlobQuotaStatus{}, false
	}
	used := q.usedBytes.Load()
	free := q.softQuotaBytes - used
	if free < 0 {
		free = 0
	}
	pct := float64(used) * 100.0 / float64(q.softQuotaBytes)
	return storage.BlobQuotaStatus{
		StoreID:        q.storeID,
		UsedBytes:      used,
		SoftQuotaBytes: q.softQuotaBytes,
		UsedPct:        pct,
		FreeBytes:      free,
		Exceeded:       used >= q.softQuotaBytes,
	}, true
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.n += int64(n)
	}
	return n, err
}

type quotaTrackedStore struct {
	objectstore.Store
	q *quotaTracker
}

func (s quotaTrackedStore) ConfiguredTransportMode() string {
	if ti, ok := s.Store.(objectstore.TransportInspector); ok {
		return ti.ConfiguredTransportMode()
	}
	return ""
}

func (s quotaTrackedStore) RawEndpointURL() string {
	if ti, ok := s.Store.(objectstore.TransportInspector); ok {
		return ti.RawEndpointURL()
	}
	return ""
}

func (s quotaTrackedStore) PresignUploadPartsBatch(ctx context.Context, key, uploadID string, partNumbers []int32, expires time.Duration) (map[int32]objectstore.PresignGrant, error) {
	return objectstore.PresignPartsBatch(ctx, s.Store, key, uploadID, partNumbers, expires)
}

func (s quotaTrackedStore) ListMultipartParts(ctx context.Context, key, uploadID string) ([]objectstore.UploadedPart, error) {
	if lister, ok := s.Store.(objectstore.MultipartPartLister); ok {
		return lister.ListMultipartParts(ctx, key, uploadID)
	}
	return []objectstore.UploadedPart{}, nil
}

func (s quotaTrackedStore) UploadPartStream(ctx context.Context, key, uploadID string, partNumber int32, body io.Reader, size int64) (string, error) {
	up, ok := s.Store.(objectstore.MultipartUploader)
	if !ok {
		return "", objectstore.ErrUnavailable
	}
	var cr *countingReader
	reader := body
	if size <= 0 && body != nil {
		cr = &countingReader{r: body}
		reader = cr
	}
	etag, err := up.UploadPartStream(ctx, key, uploadID, partNumber, reader, size)
	if err == nil {
		partSize := size
		if partSize <= 0 && cr != nil {
			partSize = cr.n
		}
		s.q.recordMultipartPart(uploadID, partNumber, partSize)
	}
	return etag, err
}

func (s quotaTrackedStore) PutObject(ctx context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	var cr *countingReader
	callIn := in
	if callIn.Size <= 0 && callIn.Body != nil {
		cr = &countingReader{r: callIn.Body}
		callIn.Body = cr
	}
	info, err := s.Store.PutObject(ctx, callIn)
	if err == nil {
		written := info.Size
		if written <= 0 && in.Size > 0 {
			written = in.Size
		}
		if written <= 0 && cr != nil {
			written = cr.n
		}
		s.q.recordWrite(ctx, in.Key, written)
	}
	return info, err
}

func (s quotaTrackedStore) CompleteMultipart(ctx context.Context, key, uploadID string, parts []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	info, err := s.Store.CompleteMultipart(ctx, key, uploadID, parts)
	if err != nil {
		return info, err
	}
	if info.Size > 0 {
		s.q.discardMultipart(uploadID)
		s.q.recordWrite(ctx, key, info.Size)
		return info, nil
	}
	if stagedTotal, known := s.q.consumeMultipartSize(uploadID, parts); known {
		info.Size = stagedTotal
		s.q.recordWrite(ctx, key, stagedTotal)
		return info, nil
	}
	s.q.triggerCalibration()
	return info, nil
}

func (s quotaTrackedStore) AbortMultipart(ctx context.Context, key, uploadID string) error {
	err := s.Store.AbortMultipart(ctx, key, uploadID)
	if err == nil || errors.Is(err, objectstore.ErrNotFound) {
		s.q.discardMultipart(uploadID)
	}
	return err
}

func (s quotaTrackedStore) DeleteObject(ctx context.Context, key string) error {
	err := s.Store.DeleteObject(ctx, key)
	if err == nil || errors.Is(err, objectstore.ErrNotFound) {
		s.q.recordDelete(ctx, key)
	}
	return err
}

type quotaTrackedTokens struct {
	LocalTokenHandler
	q *quotaTracker
}

func (t quotaTrackedTokens) VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (string, int64, error) {
	var key string
	if claims, err := t.LocalTokenHandler.VerifyToken(token, time.Time{}); err == nil {
		key = claims.Key
	}
	etag, written, err := t.LocalTokenHandler.VerifyAndWriteUpload(ctx, token, r, size)
	if err == nil {
		t.q.recordWrite(ctx, key, written)
	}
	return etag, written, err
}

func (t quotaTrackedTokens) PutMultipartPart(ctx context.Context, key, uploadID string, partNumber int32, r io.Reader) (string, error) {
	var cr *countingReader
	reader := r
	if r != nil {
		cr = &countingReader{r: r}
		reader = cr
	}
	etag, err := t.LocalTokenHandler.PutMultipartPart(ctx, key, uploadID, partNumber, reader)
	if err == nil && cr != nil {
		t.q.recordMultipartPart(uploadID, partNumber, cr.n)
	}
	return etag, err
}

type Bundle struct {
	Store       objectstore.Store
	LocalTokens LocalTokenHandler
	quota       *quotaTracker
	rawStore    objectstore.Store
	openFn      func(context.Context) error
	verifyFn    func(context.Context) error
	closeFn     func() error
}

func (b *Bundle) AttachQuotaTracker(storeID string, softQuotaBytes int64, logger *slog.Logger) {
	if b == nil || softQuotaBytes <= 0 {
		return
	}
	if b.rawStore == nil {
		b.rawStore = b.Store
	}
	qt := newQuotaTracker(storeID, softQuotaBytes, logger)
	b.quota = qt
	b.Store = quotaTrackedStore{Store: b.rawStore, q: qt}
	if b.LocalTokens != nil {
		b.LocalTokens = quotaTrackedTokens{LocalTokenHandler: b.LocalTokens, q: qt}
	}
}

func (b *Bundle) SetQuotaCalibrationInterval(d time.Duration) {
	if b == nil || b.quota == nil {
		return
	}
	b.quota.setCalibrationInterval(d)
}

func (b *Bundle) QuotaStatus() (storage.BlobQuotaStatus, bool) {
	if b == nil || b.quota == nil {
		return storage.BlobQuotaStatus{}, false
	}
	return b.quota.status()
}

func (b *Bundle) Open(ctx context.Context) error {
	if b.openFn != nil {
		if err := b.openFn(ctx); err != nil {
			return err
		}
	}
	if b.quota != nil && b.rawStore != nil {
		b.quota.calibrate(ctx, b.rawStore)
		b.quota.startBackground(b.rawStore)
	}
	return nil
}

func (b *Bundle) Verify(ctx context.Context) error {
	if b.verifyFn == nil {
		return nil
	}
	return b.verifyFn(ctx)
}

func (b *Bundle) Close() error {
	if b.quota != nil {
		b.quota.stopBackground()
	}
	if b.closeFn == nil {
		return nil
	}
	return b.closeFn()
}

func isS3Driver(driver string) bool {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case config.DriverS3, config.DriverR2, config.DriverMinIO:
		return true
	default:
		return false
	}
}

func Build(cfg config.Settings, borrowedHTTP *http.Client, gate dependency.Gate, clk clock.Source, rnd io.Reader) *Bundle {
	if isS3Driver(cfg.Driver) {
		pathStyle := cfg.PathStyle
		if !cfg.PathStyleExplicit && !pathStyle {
			pathStyle = config.ShouldDefaultPathStyle(cfg.Driver, cfg.Endpoint)
		}
		region := cfg.Region
		if region == "" && strings.EqualFold(strings.TrimSpace(cfg.Driver), config.DriverR2) {
			region = "auto"
		}
		st := s3driver.New(s3driver.Options{
			Endpoint:         cfg.Endpoint,
			Bucket:           cfg.Bucket,
			Region:           region,
			AccessKeyID:      cfg.AccessKeyID,
			SecretAccessKey:  cfg.SecretAccessKey,
			PathStyle:        pathStyle,
			AutoCreateBucket: cfg.AutoCreateBucket,
			UploadMode:       cfg.UploadMode,
			PublicBaseURL:    cfg.PublicBaseURL,
			SigningSecret:    cfg.SigningSecret,
			SSE:              cfg.SSE,
			SSEKMSKeyID:      cfg.SSEKMSKeyID,
			MaxPoolSize:      cfg.MaxPoolSize,
			Timeout:          cfg.Timeout,
			TLSConfig:        cfg.TLSConfig,
			HTTPClient:       borrowedHTTP,
			Gate:             gate,
			Clock:            clk,
		})
		return &Bundle{
			Store:       st,
			LocalTokens: st,
			openFn:      st.Open,
			verifyFn:    st.HeadBucket,
			closeFn:     st.Close,
		}
	}

	rootDir := strings.TrimSpace(cfg.LocalRoot)
	if rootDir == "" {
		rootDir = config.DefaultLocalRoot
	}
	st := localdriver.New(localdriver.Options{
		RootDir:       rootDir,
		PublicBaseURL: cfg.PublicBaseURL,
		SigningSecret: cfg.SigningSecret,
		Clock:         clk,
		Random:        rnd,
	})
	return &Bundle{
		Store:       st,
		LocalTokens: st,
		openFn:      st.Open,
		closeFn:     st.Close,
	}
}

type disabledLocalTokens struct{}

func (disabledLocalTokens) VerifyToken(string, time.Time) (LocalTokenClaims, error) {
	return LocalTokenClaims{}, objectstore.ErrUnavailable
}

func (disabledLocalTokens) VerifyAndWriteUpload(context.Context, string, io.Reader, int64) (string, int64, error) {
	return "", 0, objectstore.ErrUnavailable
}

func (disabledLocalTokens) VerifyDownload(string) (string, string, string, error) {
	return "", "", "", objectstore.ErrUnavailable
}

func (disabledLocalTokens) PutMultipartPart(context.Context, string, string, int32, io.Reader) (string, error) {
	return "", objectstore.ErrUnavailable
}

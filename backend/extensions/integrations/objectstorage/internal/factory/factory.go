package factory

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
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

type quotaTracker struct {
	storeID        string
	softQuotaBytes int64
	usedBytes      atomic.Int64
	warned90       atomic.Bool
	warned100      atomic.Bool
	logger         *slog.Logger
}

func newQuotaTracker(storeID string, softQuotaBytes int64, logger *slog.Logger) *quotaTracker {
	if softQuotaBytes <= 0 {
		return nil
	}
	return &quotaTracker{
		storeID:        storeID,
		softQuotaBytes: softQuotaBytes,
		logger:         logger,
	}
}

func (q *quotaTracker) seed(ctx context.Context, st objectstore.Store) {
	if q == nil || st == nil {
		return
	}
	var total int64
	contToken := ""
	for page := 0; page < 20; page++ {
		if ctx.Err() != nil {
			return
		}
		out, err := st.ListPrefix(ctx, "", 500, contToken)
		if err != nil {
			break
		}
		for _, obj := range out.Objects {
			if obj.Size > 0 {
				total += obj.Size
			}
		}
		if !out.Truncated || out.NextContinuationToken == "" {
			break
		}
		contToken = out.NextContinuationToken
	}
	q.usedBytes.Store(total)
	q.evaluate(ctx, "")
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

func (s quotaTrackedStore) UploadPartStream(ctx context.Context, key, uploadID string, partNumber int32, body io.Reader, size int64) (string, error) {
	up, ok := s.Store.(objectstore.MultipartUploader)
	if !ok {
		return "", objectstore.ErrUnavailable
	}
	return up.UploadPartStream(ctx, key, uploadID, partNumber, body, size)
}

func (s quotaTrackedStore) PutObject(ctx context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	var prevSize int64
	if prev, err := s.Store.HeadObject(ctx, in.Key); err == nil && prev.Size > 0 {
		prevSize = prev.Size
	}
	info, err := s.Store.PutObject(ctx, in)
	if err == nil {
		written := info.Size
		if written <= 0 && in.Size > 0 {
			written = in.Size
		}
		s.q.add(ctx, written-prevSize, in.Key)
	}
	return info, err
}

func (s quotaTrackedStore) CompleteMultipart(ctx context.Context, key, uploadID string, parts []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	var prevSize int64
	if prev, err := s.Store.HeadObject(ctx, key); err == nil && prev.Size > 0 {
		prevSize = prev.Size
	}
	info, err := s.Store.CompleteMultipart(ctx, key, uploadID, parts)
	if err == nil {
		written := info.Size
		if written <= 0 {
			if h, hErr := s.Store.HeadObject(ctx, key); hErr == nil {
				written = h.Size
			}
		}
		s.q.add(ctx, written-prevSize, key)
	}
	return info, err
}

func (s quotaTrackedStore) DeleteObject(ctx context.Context, key string) error {
	var prevSize int64
	if prev, err := s.Store.HeadObject(ctx, key); err == nil && prev.Size > 0 {
		prevSize = prev.Size
	}
	err := s.Store.DeleteObject(ctx, key)
	if err == nil || errors.Is(err, objectstore.ErrNotFound) {
		if prevSize > 0 {
			s.q.add(ctx, -prevSize, key)
		}
	}
	return err
}

type quotaTrackedTokens struct {
	LocalTokenHandler
	store objectstore.Store
	q     *quotaTracker
}

func (t quotaTrackedTokens) VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (string, int64, error) {
	var prevSize int64
	var key string
	if claims, err := t.LocalTokenHandler.VerifyToken(token, time.Time{}); err == nil && claims.Key != "" {
		key = claims.Key
		if prev, hErr := t.store.HeadObject(ctx, key); hErr == nil && prev.Size > 0 {
			prevSize = prev.Size
		}
	}
	etag, written, err := t.LocalTokenHandler.VerifyAndWriteUpload(ctx, token, r, size)
	if err == nil {
		t.q.add(ctx, written-prevSize, key)
	}
	return etag, written, err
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
		b.LocalTokens = quotaTrackedTokens{LocalTokenHandler: b.LocalTokens, store: b.rawStore, q: qt}
	}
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
		b.quota.seed(ctx, b.rawStore)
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

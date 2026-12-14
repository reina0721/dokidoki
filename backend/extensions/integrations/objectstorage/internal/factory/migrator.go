package factory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
)

// NewBlobMigrator constructs the passive storage.BlobMigrator contribution powering
// online Local <-> S3/RustFS/R2/MinIO and cross-cloud object storage migrations.
func NewBlobMigrator(base config.Settings, httpClient *http.Client, gate dependency.Gate, clk clock.Source, rnd io.Reader) storage.BlobMigrator {
	openEndpointBundle := func(ctx context.Context, ep storage.Endpoint, verify bool) (*Bundle, error) {
		cfg, _, err := EndpointToSettings(ep, base)
		if err != nil {
			return nil, err
		}
		b := Build(cfg, httpClient, gate, clk, rnd)
		if err := b.Open(ctx); err != nil {
			return nil, errors.Join(err, b.Close())
		}
		if verify {
			if err := b.Verify(ctx); err != nil {
				return nil, errors.Join(err, b.Close())
			}
		}
		return b, nil
	}

	return storage.BlobMigrator{
		ID: "objectstorage",
		HasObjects: func(ctx context.Context, ep storage.Endpoint) (bool, error) {
			b, err := openEndpointBundle(ctx, ep, false)
			if err != nil {
				return false, nil
			}
			defer func() {
				_ = b.Close() // Ephemeral source inspection bundle holds no pending mutations.
			}()
			out, err := b.Store.ListPrefix(ctx, "", 1, "")
			if err != nil {
				return false, nil
			}
			return len(out.Objects) > 0, nil
		},
		CopyAll: func(
			ctx context.Context,
			srcEP, dstEP storage.Endpoint,
			throttleBytesPerSec int64,
			onProgress func(storage.BlobMigrationProgress) error,
		) (storage.BlobMigrationProgress, error) {
			var prog storage.BlobMigrationProgress
			src, err := openEndpointBundle(ctx, srcEP, true)
			if err != nil {
				return prog, fmt.Errorf("open source blob store %q: %w", srcEP.ID, err)
			}
			defer func() {
				_ = src.Close() // Source migration bundle is read-only and released when copy finishes.
			}()

			dst, err := openEndpointBundle(ctx, dstEP, true)
			if err != nil {
				return prog, fmt.Errorf("open target blob store %q: %w", dstEP.ID, err)
			}
			defer func() {
				_ = dst.Close() // Target migration bundle flushes each PutObject synchronously before closing.
			}()

			pacer := newBandwidthPacer(throttleBytesPerSec)
			contToken := ""
			for {
				if err := ctx.Err(); err != nil {
					return prog, err
				}
				page, err := src.Store.ListPrefix(ctx, "", 200, contToken)
				if err != nil {
					return prog, fmt.Errorf("list source objects: %w", err)
				}
				for _, obj := range page.Objects {
					if err := ctx.Err(); err != nil {
						return prog, err
					}
					if dstInfo, hErr := dst.Store.HeadObject(ctx, obj.Key); hErr == nil && dstInfo.Size == obj.Size && obj.Size > 0 {
						prog.CopiedObjects++
						prog.CopiedBytes += obj.Size
						if onProgress != nil {
							if pErr := onProgress(prog); pErr != nil {
								return prog, pErr
							}
						}
						continue
					}
					got, err := src.Store.GetObject(ctx, objectstore.GetInput{Key: obj.Key})
					if err != nil {
						if errors.Is(err, objectstore.ErrNotFound) {
							continue
						}
						return prog, fmt.Errorf("read source object %q: %w", obj.Key, err)
					}
					reader := pacer.wrap(ctx, got.Body)
					_, putErr := dst.Store.PutObject(ctx, objectstore.PutInput{
						Key:         obj.Key,
						Body:        reader,
						Size:        got.ContentLength,
						ContentType: got.Info.ContentType,
					})
					_ = got.Body.Close() // Source stream has been consumed or aborted before advancing.
					if putErr != nil {
						return prog, fmt.Errorf("write target object %q: %w", obj.Key, putErr)
					}
					prog.CopiedObjects++
					prog.CopiedBytes += got.ContentLength
					if onProgress != nil {
						if pErr := onProgress(prog); pErr != nil {
							return prog, pErr
						}
					}
				}
				if !page.Truncated || page.NextContinuationToken == "" {
					break
				}
				contToken = page.NextContinuationToken
			}
			return prog, nil
		},
	}
}

type bandwidthPacer struct {
	bytesPerSec int64
	started     time.Time
	transferred int64
}

func newBandwidthPacer(bps int64) *bandwidthPacer {
	if bps <= 0 {
		return nil
	}
	return &bandwidthPacer{bytesPerSec: bps, started: time.Now()}
}

func (p *bandwidthPacer) wrap(ctx context.Context, r io.Reader) io.Reader {
	if p == nil {
		return r
	}
	return &pacedReader{ctx: ctx, r: r, p: p}
}

type pacedReader struct {
	ctx context.Context
	r   io.Reader
	p   *bandwidthPacer
}

func (pr *pacedReader) Read(buf []byte) (int, error) {
	if err := pr.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := pr.r.Read(buf)
	if n > 0 && pr.p != nil && pr.p.bytesPerSec > 0 {
		pr.p.transferred += int64(n)
		expected := time.Duration(float64(pr.p.transferred) / float64(pr.p.bytesPerSec) * float64(time.Second))
		elapsed := time.Since(pr.p.started)
		if wait := expected - elapsed; wait > 2*time.Millisecond {
			timer := time.NewTimer(wait)
			select {
			case <-pr.ctx.Done():
				timer.Stop()
				return n, pr.ctx.Err()
			case <-timer.C:
			}
		}
	}
	return n, err
}

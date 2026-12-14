package factory

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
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

type Bundle struct {
	Store       objectstore.Store
	LocalTokens LocalTokenHandler
	openFn      func(context.Context) error
	verifyFn    func(context.Context) error
	closeFn     func() error
}

func (b *Bundle) Open(ctx context.Context) error {
	if b.openFn == nil {
		return nil
	}
	return b.openFn(ctx)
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

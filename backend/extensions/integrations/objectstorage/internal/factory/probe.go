package factory

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/s3driver"
)

const defaultProbeTimeout = 10 * time.Second

// Probers constructs the connectivity probers contributed by objectstorage to storage.probers@1.
func Probers(httpClient *http.Client) []storage.EndpointProber {
	s3Probe := func(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
		return ProbeS3(ctx, ep, httpClient)
	}
	return []storage.EndpointProber{
		{
			ID:      "local",
			Drivers: []string{"local", "fs", "filesystem"},
			Probe:   ProbeLocal,
		},
		{
			ID:      "s3",
			Drivers: []string{"s3"},
			Probe:   s3Probe,
		},
		{
			ID:      "r2",
			Drivers: []string{"r2"},
			Probe:   s3Probe,
		},
		{
			ID:      "minio",
			Drivers: []string{"minio"},
			Probe:   s3Probe,
		},
	}
}

// ProbeLocal verifies that the target local blob directory can be created and written to.
func ProbeLocal(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  firstNonEmpty(strings.ToLower(strings.TrimSpace(ep.Driver)), config.DriverLocal),
		Kind:    storage.KindBlob,
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	dir := firstNonEmpty(ep.Path, ep.Options["root"], ep.Options["localRoot"], ep.Options["local_root"], config.DefaultLocalRoot)
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	f, err := os.CreateTemp(dir, ".dokidoki-blob-probe-*")
	if err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	probePath := f.Name()
	_, writeErr := f.Write([]byte("ok"))
	closeErr := f.Close()
	removeErr := os.Remove(probePath)
	if writeErr != nil {
		res.Error = writeErr.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	if closeErr != nil {
		res.Error = closeErr.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	if removeErr != nil {
		res.Error = removeErr.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{"path": dir}
	return res
}

// ProbeS3 executes a real HeadBucket request against an S3/R2/MinIO endpoint.
func ProbeS3(ctx context.Context, ep storage.Endpoint, httpClient *http.Client) storage.ProbeResult {
	start := time.Now()
	driver := firstNonEmpty(strings.ToLower(strings.TrimSpace(ep.Driver)), config.DriverS3)
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  driver,
		Kind:    storage.KindBlob,
	}
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := withEndpointTimeout(ctx, ep.Timeout, defaultProbeTimeout)
	defer cancel()

	cfg, _, err := EndpointToSettings(ep, config.Settings{Driver: driver})
	if err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	if cfg.Bucket == "" {
		res.Error = "missing bucket"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		res.Error = "missing access key credentials"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	hc := httpClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultProbeTimeout}
	}

	st := s3driver.New(s3driver.Options{
		Endpoint:        cfg.Endpoint,
		Bucket:          cfg.Bucket,
		Region:          cfg.Region,
		AccessKeyID:     cfg.AccessKeyID,
		SecretAccessKey: cfg.SecretAccessKey,
		PathStyle:       cfg.PathStyle,
		HTTPClient:      hc,
	})
	if err := st.HeadBucket(probeCtx); err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{
		"bucket":   cfg.Bucket,
		"endpoint": cfg.Endpoint,
	}
	return res
}

func withEndpointTimeout(ctx context.Context, raw string, fallback time.Duration) (context.Context, context.CancelFunc) {
	d := fallback
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		if parsed, err := time.ParseDuration(trimmed); err == nil && parsed > 0 {
			d = parsed
		}
	}
	return context.WithTimeout(ctx, d)
}

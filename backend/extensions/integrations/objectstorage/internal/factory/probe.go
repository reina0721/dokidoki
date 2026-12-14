package factory

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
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
			Drivers: []string{"local", "local_fs", "fs", "filesystem"},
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
		res.Stage = storage.ProbeStageNetwork
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	dir := firstNonEmpty(ep.Path, ep.Options["root"], ep.Options["localRoot"], ep.Options["local_root"], config.DefaultLocalRoot)
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		res.Stage = storage.ProbeStageTarget
		res.HintCode = "local_dir_unwritable"
		res.Hint = "本地存储目录无法创建：请检查宿主机挂载路径与容器运行用户的读写权限。"
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	f, err := os.CreateTemp(dir, ".dokidoki-blob-probe-*")
	if err != nil {
		res.Stage = storage.ProbeStageTarget
		res.HintCode = "local_dir_unwritable"
		res.Hint = "本地存储目录无写入权限：请检查目录属主与文件系统只读挂载状态。"
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	probePath := f.Name()
	_, writeErr := f.Write([]byte("ok"))
	closeErr := f.Close()
	removeErr := os.Remove(probePath)
	for _, ioErr := range []error{writeErr, closeErr, removeErr} {
		if ioErr != nil {
			res.Stage = storage.ProbeStageTarget
			res.HintCode = "local_io_failed"
			res.Hint = "本地存储目录读写校验失败：请检查磁盘剩余空间与挂载权限。"
			res.Error = ioErr.Error()
			res.LatencyMs = time.Since(start).Milliseconds()
			return res
		}
	}

	res.Reachable = true
	res.Stage = storage.ProbeStageReady
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{"path": dir}
	return res
}

// ProbeS3 executes a 5-stage administrator HeadBucket/CreateBucket probe against an S3/R2/MinIO/RustFS endpoint,
// providing human-readable failure diagnostics and automatic Path-Style fallback detection.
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
		res.Stage = storage.ProbeStageTLS
		if !strings.Contains(strings.ToLower(err.Error()), "tls") && !strings.Contains(strings.ToLower(err.Error()), "cert") {
			res.Stage = storage.ProbeStageAddress
		}
		res.HintCode = "invalid_endpoint_options"
		res.Hint = "连接参数或证书格式有误：" + err.Error()
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	if cfg.Bucket == "" {
		res.Stage = storage.ProbeStageTarget
		res.HintCode = "missing_bucket"
		res.Hint = "请填写对象存储桶名称（Bucket）。"
		res.Error = "missing bucket"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		res.Stage = storage.ProbeStageAuth
		res.HintCode = "missing_credentials"
		res.Hint = "请完整填写 Access Key ID 与 Secret Access Key。"
		res.Error = "missing access key credentials"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	hc := httpClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultProbeTimeout}
	}

	buildProbeStore := func(usePathStyle bool) *s3driver.Store {
		return s3driver.New(s3driver.Options{
			Endpoint:         cfg.Endpoint,
			Bucket:           cfg.Bucket,
			Region:           cfg.Region,
			AccessKeyID:      cfg.AccessKeyID,
			SecretAccessKey:  cfg.SecretAccessKey,
			PathStyle:        usePathStyle,
			AutoCreateBucket: cfg.AutoCreateBucket,
			UploadMode:       cfg.UploadMode,
			PublicBaseURL:    cfg.PublicBaseURL,
			SSE:              cfg.SSE,
			SSEKMSKeyID:      cfg.SSEKMSKeyID,
			MaxPoolSize:      cfg.MaxPoolSize,
			Timeout:          cfg.Timeout,
			TLSConfig:        cfg.TLSConfig,
			HTTPClient:       hc,
		})
	}

	diag := buildProbeStore(cfg.PathStyle).DiagnoseProbe(probeCtx)

	// If the user explicitly turned off PathStyle on a custom/NAT endpoint and hit a DNS/gateway failure,
	// test PathStyle=true automatically so we can tell them with certainty that Path-Style fixes it.
	if !diag.Reachable && !cfg.PathStyle && cfg.Endpoint != "" &&
		(diag.Stage == storage.ProbeStageAddress || diag.Stage == storage.ProbeStageNetwork) {
		altCtx, altCancel := context.WithTimeout(ctx, 3*time.Second)
		altDiag := buildProbeStore(true).DiagnoseProbe(altCtx)
		altCancel()
		if altDiag.Reachable || altDiag.Stage == storage.ProbeStageAuth || altDiag.Stage == storage.ProbeStageTarget {
			res.Stage = storage.ProbeStageAddress
			res.HintCode = "path_style_required"
			res.Hint = "该对象存储网关不支持虚拟子域名模式（拼出子域名后被网关断开）；开启「Path-Style 路径寻址模式」后服务端已正常响应！请打开 Path-Style 开关后重新测试。"
			res.Error = diag.Error
			res.EffectiveOptions = map[string]string{"pathStyle": "true"}
			res.LatencyMs = time.Since(start).Milliseconds()
			return res
		}
	}

	res.LatencyMs = time.Since(start).Milliseconds()
	res.Stage = diag.Stage
	res.HintCode = diag.HintCode
	res.Hint = diag.Hint
	res.EffectiveOptions = map[string]string{
		"pathStyle": strconv.FormatBool(cfg.PathStyle),
	}
	if !diag.Reachable {
		res.Error = diag.Error
		return res
	}

	res.Reachable = true
	res.Details = map[string]string{
		"bucket":    cfg.Bucket,
		"endpoint":  cfg.Endpoint,
		"pathStyle": strconv.FormatBool(cfg.PathStyle),
	}
	if diag.BucketCreated {
		res.Details["bucketCreated"] = "true"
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

package config

import (
	"context"
	"crypto/tls"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

const (
	DriverLocal      = "local"
	DriverS3         = "s3"
	DriverR2         = "r2"
	DriverMinIO      = "minio"
	DefaultLocalRoot = "./data/blobs"
)

type Settings struct {
	Driver           string
	Endpoint         string
	Bucket           string
	Region           string
	AccessKeyID      string
	SecretAccessKey  string
	PathStyle        bool
	PathStyleExplicit bool
	AutoCreateBucket bool
	UploadMode       string // "" (inherit) | "auto" | "proxy" | "direct"
	SSE              string // "" | "AES256" | "aws:kms"
	SSEKMSKeyID      string
	SoftQuotaGB      int64
	SoftQuotaBytes   int64
	LocalRoot        string
	PublicBaseURL    string
	SigningSecret    string
	Timeout          time.Duration
	MaxPoolSize      int
	TLSConfig        *tls.Config
	TLSFingerprint   string
	Budget           dependency.Policy
}

// EffectiveSoftQuotaBytes resolves the active soft quota ceiling in bytes (0 = disabled).
func (s Settings) EffectiveSoftQuotaBytes() int64 {
	if s.SoftQuotaBytes > 0 {
		return s.SoftQuotaBytes
	}
	if s.SoftQuotaGB > 0 {
		return s.SoftQuotaGB << 30
	}
	return 0
}

// ShouldDefaultPathStyle returns true whenever an S3-compatible endpoint should default to
// Path-Style addressing (<endpoint>/<bucket>/<key>) rather than Virtual-Hosted subdomain
// addressing (<bucket>.<endpoint>/<key>). Custom ports (e.g. :9000), IP literals, single-label
// container hosts, and non-AWS/R2 custom/NAT domains automatically default to Path-Style.
func ShouldDefaultPathStyle(driver, rawEndpoint string) bool {
	drv := strings.ToLower(strings.TrimSpace(driver))
	if drv == DriverMinIO {
		return true
	}
	ep := strings.TrimSpace(rawEndpoint)
	if ep == "" {
		return false
	}
	u, err := url.Parse(ep)
	if err != nil || u.Host == "" {
		return true
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port != "" && port != "80" && port != "443" {
		return true
	}
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return true
	}
	if strings.HasSuffix(host, ".amazonaws.com") || strings.HasSuffix(host, ".amazonaws.com.cn") || strings.HasSuffix(host, ".r2.cloudflarestorage.com") {
		return false
	}
	// Self-hosted RustFS, MinIO, Garage, SeaweedFS, Ceph, or NAT-forwarded gateways default safely to Path-Style.
	return true
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}

	driverRaw, _ := s.Lookup("OBJECT_STORAGE_DRIVER")
	driver := strings.ToLower(strings.TrimSpace(driverRaw))
	if driver == "" {
		driver = DriverLocal
	}
	switch driver {
	case DriverLocal, DriverS3, DriverR2, DriverMinIO:
	default:
		return Settings{}, configport.InvalidField(s, "OBJECT_STORAGE_DRIVER")
	}

	endpoint, _ := s.Lookup("OBJECT_STORAGE_ENDPOINT")
	endpoint = strings.TrimSpace(endpoint)
	if endpoint != "" && !validHTTPURL(endpoint) {
		return Settings{}, configport.InvalidField(s, "OBJECT_STORAGE_ENDPOINT")
	}

	bucket, _ := s.Lookup("OBJECT_STORAGE_BUCKET")
	bucket = strings.TrimSpace(bucket)

	region, _ := s.Lookup("OBJECT_STORAGE_REGION")
	region = strings.TrimSpace(region)

	accessKeyID, _ := s.Lookup("OBJECT_STORAGE_ACCESS_KEY_ID")
	accessKeyID = strings.TrimSpace(accessKeyID)

	secretAccessKey, _ := s.Lookup("OBJECT_STORAGE_SECRET_ACCESS_KEY")
	secretAccessKey = strings.TrimSpace(secretAccessKey)

	var pathStyle bool
	var pathStyleExplicit bool
	if rawPathStyle, ok := s.Lookup("OBJECT_STORAGE_PATH_STYLE"); ok && strings.TrimSpace(rawPathStyle) != "" {
		trimmedPS := strings.TrimSpace(rawPathStyle)
		if !strings.EqualFold(trimmedPS, "auto") {
			parsed, err := strconv.ParseBool(trimmedPS)
			if err != nil {
				return Settings{}, configport.InvalidField(s, "OBJECT_STORAGE_PATH_STYLE")
			}
			pathStyle = parsed
			pathStyleExplicit = true
		}
	}
	if !pathStyleExplicit {
		pathStyle = ShouldDefaultPathStyle(driver, endpoint)
	}

	localRoot, _ := s.Lookup("OBJECT_STORAGE_LOCAL_ROOT")
	localRoot = strings.TrimSpace(localRoot)
	if localRoot != "" {
		if strings.ContainsRune(localRoot, '\x00') {
			return Settings{}, configport.InvalidField(s, "OBJECT_STORAGE_LOCAL_ROOT")
		}
		localRoot = filepath.Clean(localRoot)
	} else if driver == DriverLocal {
		localRoot = DefaultLocalRoot
	}

	publicBaseURL, _ := s.Lookup("OBJECT_STORAGE_PUBLIC_BASE_URL")
	publicBaseURL = strings.TrimRight(strings.TrimSpace(publicBaseURL), "/")
	if publicBaseURL != "" && !validHTTPURL(publicBaseURL) {
		return Settings{}, configport.InvalidField(s, "OBJECT_STORAGE_PUBLIC_BASE_URL")
	}

	signingSecret, _ := s.Lookup("OBJECT_STORAGE_SIGNING_SECRET")
	signingSecret = strings.TrimSpace(signingSecret)

	budget, err := dependency.LoadPolicy(s, "OBJECT_STORAGE_DEPENDENCY_POLICY")
	if err != nil {
		return Settings{}, err
	}

	return Settings{
		Driver:            driver,
		Endpoint:          endpoint,
		Bucket:            bucket,
		Region:            region,
		AccessKeyID:       accessKeyID,
		SecretAccessKey:   secretAccessKey,
		PathStyle:         pathStyle,
		PathStyleExplicit: pathStyleExplicit,
		LocalRoot:         localRoot,
		PublicBaseURL:     publicBaseURL,
		SigningSecret:     signingSecret,
		Budget:            budget,
	}, ctx.Err()
}

func validHTTPURL(raw string) bool {
	if strings.ContainsAny(raw, " \\\r\n\t#") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

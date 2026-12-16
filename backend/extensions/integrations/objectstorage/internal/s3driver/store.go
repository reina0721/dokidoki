package s3driver

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/localdriver"
)

const (
	defaultRegion     = "us-east-1"
	defaultPresignTTL = 15 * time.Minute
	maxListKeys       = 1000
	maxPartNumber     = int32(10000)
)

type Options struct {
	Endpoint         string
	Bucket           string
	Region           string
	AccessKeyID      string
	SecretAccessKey  string
	PathStyle        bool
	AutoCreateBucket bool
	UploadMode       string
	PublicBaseURL    string
	SigningSecret    string
	SSE              string
	SSEKMSKeyID      string
	MaxPoolSize      int
	Timeout          time.Duration
	TLSConfig        *tls.Config
	HTTPClient       *http.Client
	Gate             dependency.Gate
	Clock            clock.Source
}

type Store struct {
	endpoint         string
	bucket           string
	region           string
	autoCreateBucket bool
	uploadMode       string
	publicBaseURL    string
	sse              string
	sseKMSKeyID      string
	relayKey         []byte
	client           *s3.Client
	presigner        *s3.PresignClient
	gate             dependency.Gate
	clock            clock.Source
}

func cloneConfiguredTransport(base http.RoundTripper, tlsCfg *tls.Config, maxPool int) http.RoundTripper {
	if tlsCfg == nil && maxPool <= 0 {
		return base
	}
	var ht *http.Transport
	if existing, ok := base.(*http.Transport); ok && existing != nil {
		ht = existing.Clone()
	} else if def, ok := http.DefaultTransport.(*http.Transport); ok && def != nil {
		ht = def.Clone()
	} else {
		ht = &http.Transport{}
	}
	if tlsCfg != nil {
		ht.TLSClientConfig = tlsCfg.Clone()
	}
	if maxPool > 0 {
		ht.MaxIdleConnsPerHost = maxPool
		ht.MaxConnsPerHost = maxPool
		if maxPool > ht.MaxIdleConns {
			ht.MaxIdleConns = maxPool * 2
		}
	}
	return ht
}

func New(opts Options) *Store {
	uploadMode := strings.ToLower(strings.TrimSpace(opts.UploadMode))
	if uploadMode != "" {
		uploadMode = objectstore.NormalizeTransportMode(uploadMode)
	}
	st := &Store{
		endpoint:         strings.TrimSpace(opts.Endpoint),
		bucket:           strings.TrimSpace(opts.Bucket),
		region:           strings.TrimSpace(opts.Region),
		autoCreateBucket: opts.AutoCreateBucket,
		uploadMode:       uploadMode,
		publicBaseURL:    strings.TrimRight(strings.TrimSpace(opts.PublicBaseURL), "/"),
		sse:              strings.TrimSpace(opts.SSE),
		sseKMSKeyID:      strings.TrimSpace(opts.SSEKMSKeyID),
		relayKey:         deriveRelayKey(opts.SigningSecret, opts.Endpoint, opts.Bucket, opts.AccessKeyID, opts.SecretAccessKey),
		gate:             opts.Gate,
		clock:            opts.Clock,
	}
	if st.bucket == "" || opts.AccessKeyID == "" || opts.SecretAccessKey == "" || opts.HTTPClient == nil {
		return st
	}

	region := st.region
	if region == "" {
		region = defaultRegion
	}

	timeout := opts.HTTPClient.Timeout
	if opts.Timeout > 0 {
		timeout = opts.Timeout
	}

	// Borrow transport and apply store-scoped TLS / pool sizing without mutating shared pools.
	httpClient := &http.Client{
		Transport: cloneConfiguredTransport(opts.HTTPClient.Transport, opts.TLSConfig, opts.MaxPoolSize),
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	s3Opts := s3.Options{
		Region:                     region,
		Credentials:                aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(opts.AccessKeyID, opts.SecretAccessKey, "")),
		HTTPClient:                 httpClient,
		UsePathStyle:               opts.PathStyle,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	if st.endpoint != "" {
		s3Opts.BaseEndpoint = aws.String(st.endpoint)
	}

	client := s3.New(s3Opts)
	st.client = client
	st.presigner = s3.NewPresignClient(client)
	return st
}

func (s *Store) ConfiguredTransportMode() string { return s.uploadMode }
func (s *Store) RawEndpointURL() string          { return s.endpoint }

func (s *Store) DriverName() string { return "s3" }

func (s *Store) Open(context.Context) error { return nil }

func (s *Store) Close() error { return nil }

// HeadBucket verifies bucket reachability and credentials against the configured S3 endpoint,
// automatically creating the bucket first when AutoCreateBucket is enabled and the bucket does not yet exist.
func (s *Store) HeadBucket(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.configured(); err != nil {
		return err
	}
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		_, callErr := s.client.HeadBucket(callCtx, &s3.HeadBucketInput{
			Bucket: aws.String(s.bucket),
		})
		if callErr != nil && s.autoCreateBucket && isBucketMissingError(callErr) {
			if createErr := s.createBucketRaw(callCtx); createErr == nil {
				_, callErr = s.client.HeadBucket(callCtx, &s3.HeadBucketInput{
					Bucket: aws.String(s.bucket),
				})
			}
		}
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	return err
}

func (s *Store) createBucketRaw(ctx context.Context) error {
	in := &s3.CreateBucketInput{
		Bucket: aws.String(s.bucket),
	}
	// Only attach LocationConstraint on official regional AWS endpoints outside us-east-1;
	// MinIO, RustFS, R2, and us-east-1 reject or ignore region constraints.
	if s.endpoint == "" && s.region != "" && s.region != defaultRegion && !strings.EqualFold(s.region, "auto") {
		in.CreateBucketConfiguration = &types.CreateBucketConfiguration{
			LocationConstraint: types.BucketLocationConstraint(s.region),
		}
	}
	_, err := s.client.CreateBucket(ctx, in)
	if err != nil {
		var owned *types.BucketAlreadyOwnedByYou
		var exists *types.BucketAlreadyExists
		if errors.As(err, &owned) || errors.As(err, &exists) {
			return nil
		}
	}
	return err
}

func isBucketMissingError(err error) bool {
	if err == nil {
		return false
	}
	var notFound *types.NotFound
	var noBucket *types.NoSuchBucket
	if errors.As(err, &notFound) || errors.As(err, &noBucket) {
		return true
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchBucket", "NotFound":
			return true
		}
	}
	return false
}

// ProbeDiagnosis holds unmasked 5-stage admin probe diagnostics before secret scrubbing.
type ProbeDiagnosis struct {
	Reachable     bool
	Stage         string
	HintCode      string
	Hint          string
	Error         string
	BucketCreated bool
	BucketMissing bool
}

// DiagnoseProbe performs an unmasked administrator connectivity check against the S3 endpoint,
// reporting exact DNS/TCP/TLS/Auth/Bucket stage failures without swallowing details behind C-end HTTPFailure.
func (s *Store) DiagnoseProbe(ctx context.Context) ProbeDiagnosis {
	if err := ctx.Err(); err != nil {
		return ProbeDiagnosis{Stage: storage.ProbeStageNetwork, HintCode: "context_canceled", Error: err.Error()}
	}
	if err := s.configured(); err != nil {
		return ProbeDiagnosis{
			Stage:    storage.ProbeStageAddress,
			HintCode: "incomplete_config",
			Hint:     "请完整填写存储桶名称（Bucket）、Access Key ID 与 Secret Access Key。",
			Error:    err.Error(),
		}
	}

	_, callErr := s.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.bucket),
	})
	bucketCreated := false
	if callErr != nil && s.autoCreateBucket && isBucketMissingError(callErr) {
		if createErr := s.createBucketRaw(ctx); createErr == nil {
			bucketCreated = true
			_, callErr = s.client.HeadBucket(ctx, &s3.HeadBucketInput{
				Bucket: aws.String(s.bucket),
			})
		} else {
			callErr = createErr
		}
	}
	if callErr == nil {
		return ProbeDiagnosis{
			Reachable:     true,
			Stage:         storage.ProbeStageReady,
			BucketCreated: bucketCreated,
		}
	}

	var apiErr smithy.APIError
	apiCode := ""
	apiMsg := ""
	if errors.As(callErr, &apiErr) {
		apiCode = apiErr.ErrorCode()
		apiMsg = apiErr.ErrorMessage()
	}

	var respErr *smithyhttp.ResponseError
	if errors.As(callErr, &respErr) {
		status := respErr.HTTPStatusCode()
		switch {
		case status == http.StatusNotFound || apiCode == "NoSuchBucket" || apiCode == "NotFound":
			return ProbeDiagnosis{
				Stage:         storage.ProbeStageTarget,
				HintCode:      "bucket_not_found",
				BucketMissing: true,
				Hint:          fmt.Sprintf("已成功连上对象存储服务，但存储桶 %q 尚不存在。请核对已有桶名，或开启「桶不存在时自动创建」开关。", s.bucket),
				Error:         fmt.Sprintf("bucket %q does not exist (HTTP 404 %s)", s.bucket, apiCode),
			}
		case status == http.StatusForbidden || status == http.StatusUnauthorized:
			hint := "访问密钥鉴权被拒绝：请核对 Access Key ID、Secret Access Key 是否正确，以及该密钥是否拥有此存储桶的读写权限（时间偏差超过 15 分钟也会导致签名失效）。"
			switch apiCode {
			case "InvalidAccessKeyId":
				hint = "Access Key ID 不存在：请核对所填的 Access Key ID 是否正确。"
			case "SignatureDoesNotMatch":
				hint = "Secret Access Key 签名不匹配：请重新核对 Secret Access Key，并检查 Region 区域设置。"
			case "RequestTimeTooSkewed":
				hint = "服务器系统时钟与对象存储时间偏差过大（超过 15 分钟），请同步 NTP 时间。"
			}
			detail := fmt.Sprintf("authentication rejected (HTTP %d", status)
			if apiCode != "" {
				detail += " " + apiCode
			}
			if apiMsg != "" {
				detail += ": " + apiMsg
			}
			detail += ")"
			return ProbeDiagnosis{
				Stage:    storage.ProbeStageAuth,
				HintCode: "auth_denied",
				Hint:     hint,
				Error:    detail,
			}
		case status == http.StatusMovedPermanently || status == http.StatusTemporaryRedirect || status == http.StatusPermanentRedirect:
			return ProbeDiagnosis{
				Stage:    storage.ProbeStageTarget,
				HintCode: "region_or_endpoint_redirect",
				Hint:     "存储桶区域（Region）或 Endpoint 地址发生了重定向：请核对存储桶实际所在的 Region（自建存储通常填 auto 或 us-east-1）及 Path-Style 开关。",
				Error:    fmt.Sprintf("endpoint redirected (HTTP %d %s)", status, apiCode),
			}
		case status == http.StatusBadRequest:
			return ProbeDiagnosis{
				Stage:    storage.ProbeStageTarget,
				HintCode: "bad_s3_request",
				Hint:     "请求格式被服务端拒绝（HTTP 400）：常见于 Region 名称不被该服务端接受（建议填 auto 或 us-east-1）或未开启 Path-Style。",
				Error:    fmt.Sprintf("bad request (HTTP 400 %s %s)", apiCode, apiMsg),
			}
		default:
			return ProbeDiagnosis{
				Stage:    storage.ProbeStageNetwork,
				HintCode: "upstream_http_error",
				Hint:     fmt.Sprintf("对象存储服务端返回 HTTP %d 异常，请检查远端服务运行状态。", status),
				Error:    fmt.Sprintf("HTTP %d %s %s", status, apiCode, apiMsg),
			}
		}
	}

	stage, code, hint := storage.ClassifyProbeTransportError(callErr)
	return ProbeDiagnosis{
		Stage:    stage,
		HintCode: code,
		Hint:     hint,
		Error:    callErr.Error(),
	}
}

func (s *Store) configured() error {
	if s.client == nil || s.presigner == nil || s.bucket == "" {
		return objectstore.ErrUnavailable
	}
	return nil
}

func (s *Store) runGated(ctx context.Context, fn func(context.Context) (upstreamFailure bool, err error)) error {
	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return err
	}
	upstreamFailure := false
	defer func() {
		finish(upstreamFailure && parent.Err() == nil && !errors.Is(err, context.Canceled))
	}()
	upstreamFailure, err = fn(gatedCtx)
	return err
}

func (s *Store) PutObject(ctx context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.ObjectInfo{}, err
	}
	if !objectstore.ValidObjectKey(in.Key) {
		return objectstore.ObjectInfo{}, objectstore.ErrInvalidKey
	}
	if err := s.configured(); err != nil {
		return objectstore.ObjectInfo{}, err
	}

	body := in.Body
	if body == nil {
		body = bytes.NewReader(nil)
	}
	input := &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(in.Key),
		Body:   body,
	}
	if in.Size > 0 {
		input.ContentLength = aws.Int64(in.Size)
	} else if in.Body == nil {
		input.ContentLength = aws.Int64(0)
	}
	if ct := strings.TrimSpace(in.ContentType); ct != "" {
		input.ContentType = aws.String(ct)
	}
	if cc := strings.TrimSpace(in.CacheControl); cc != "" {
		input.CacheControl = aws.String(cc)
	}
	if len(in.Metadata) > 0 {
		input.Metadata = in.Metadata
	}
	s.applyPutSSE(input)

	var out *s3.PutObjectOutput
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		var callErr error
		out, callErr = s.client.PutObject(callCtx, input)
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}

	return objectstore.ObjectInfo{
		Key:          in.Key,
		Size:         in.Size,
		ETag:         trimETag(aws.ToString(out.ETag)),
		ContentType:  strings.TrimSpace(in.ContentType),
		LastModified: clock.Now(s.clock).UTC(),
	}, nil
}

func (s *Store) GetObject(ctx context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.GetOutput{}, err
	}
	if !objectstore.ValidObjectKey(in.Key) {
		return objectstore.GetOutput{}, objectstore.ErrInvalidKey
	}
	if err := s.configured(); err != nil {
		return objectstore.GetOutput{}, err
	}

	input := &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(in.Key),
	}
	if in.Start != nil || in.End != nil {
		rng, err := formatRangeHeader(in.Start, in.End)
		if err != nil {
			return objectstore.GetOutput{}, err
		}
		input.Range = aws.String(rng)
	}

	var out *s3.GetObjectOutput
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		var callErr error
		out, callErr = s.client.GetObject(callCtx, input)
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	if err != nil {
		return objectstore.GetOutput{}, err
	}

	contentLen := aws.ToInt64(out.ContentLength)
	info := objectstore.ObjectInfo{
		Key:          in.Key,
		Size:         contentLen,
		ETag:         trimETag(aws.ToString(out.ETag)),
		ContentType:  aws.ToString(out.ContentType),
		LastModified: aws.ToTime(out.LastModified).UTC(),
	}
	return objectstore.GetOutput{
		Body:          out.Body,
		Info:          info,
		ContentLength: contentLen,
		ContentRange:  aws.ToString(out.ContentRange),
	}, nil
}

func (s *Store) HeadObject(ctx context.Context, key string) (objectstore.ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.ObjectInfo{}, err
	}
	if !objectstore.ValidObjectKey(key) {
		return objectstore.ObjectInfo{}, objectstore.ErrInvalidKey
	}
	if err := s.configured(); err != nil {
		return objectstore.ObjectInfo{}, err
	}

	var out *s3.HeadObjectOutput
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		var callErr error
		out, callErr = s.client.HeadObject(callCtx, &s3.HeadObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(key),
		})
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}

	return objectstore.ObjectInfo{
		Key:          key,
		Size:         aws.ToInt64(out.ContentLength),
		ETag:         trimETag(aws.ToString(out.ETag)),
		ContentType:  aws.ToString(out.ContentType),
		LastModified: aws.ToTime(out.LastModified).UTC(),
	}, nil
}

func (s *Store) DeleteObject(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !objectstore.ValidObjectKey(key) {
		return objectstore.ErrInvalidKey
	}
	if err := s.configured(); err != nil {
		return err
	}

	return s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		_, callErr := s.client.DeleteObject(callCtx, &s3.DeleteObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(key),
		})
		mapped, failed := mapS3Error(callErr)
		if errors.Is(mapped, objectstore.ErrNotFound) {
			return false, nil
		}
		return failed, mapped
	})
}

func (s *Store) ListPrefix(ctx context.Context, prefix string, maxKeys int, continuationToken string) (objectstore.ListOutput, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.ListOutput{}, err
	}
	if err := s.configured(); err != nil {
		return objectstore.ListOutput{}, err
	}
	if maxKeys <= 0 || maxKeys > maxListKeys {
		maxKeys = maxListKeys
	}

	input := &s3.ListObjectsV2Input{
		Bucket:  aws.String(s.bucket),
		MaxKeys: aws.Int32(int32(maxKeys)),
	}
	if prefix != "" {
		input.Prefix = aws.String(prefix)
	}
	if continuationToken != "" {
		input.ContinuationToken = aws.String(continuationToken)
	}

	var out *s3.ListObjectsV2Output
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		var callErr error
		out, callErr = s.client.ListObjectsV2(callCtx, input)
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	if err != nil {
		return objectstore.ListOutput{}, err
	}

	items := make([]objectstore.ObjectInfo, 0, len(out.Contents))
	for _, obj := range out.Contents {
		items = append(items, objectstore.ObjectInfo{
			Key:          aws.ToString(obj.Key),
			Size:         aws.ToInt64(obj.Size),
			ETag:         trimETag(aws.ToString(obj.ETag)),
			LastModified: aws.ToTime(obj.LastModified).UTC(),
		})
	}
	return objectstore.ListOutput{
		Objects:               items,
		NextContinuationToken: aws.ToString(out.NextContinuationToken),
		Truncated:             aws.ToBool(out.IsTruncated),
	}, nil
}

func (s *Store) PresignPut(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.PresignGrant{}, err
	}
	if !objectstore.ValidObjectKey(in.Key) {
		return objectstore.PresignGrant{}, objectstore.ErrInvalidKey
	}
	if err := s.configured(); err != nil {
		return objectstore.PresignGrant{}, err
	}

	expires := normalizeTTL(in.Expires)
	input := &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(in.Key),
	}
	if ct := strings.TrimSpace(in.ContentType); ct != "" {
		input.ContentType = aws.String(ct)
	}
	req, err := s.presigner.PresignPutObject(ctx, input, s3.WithPresignExpires(expires))
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	expTime := clock.Now(s.clock).UTC().Add(expires)
	signedHeaders := flattenSignedHeaders(req.SignedHeader)

	var relayURL string
	if token, tErr := s.signRelayToken(localdriver.LocalTokenClaims{
		Action:      relayActionPut,
		Key:         in.Key,
		ContentType: strings.TrimSpace(in.ContentType),
		Disposition: strings.TrimSpace(in.ContentDisposition),
		MaxBytes:    in.MaxBytes,
		ExpiresAt:   expTime.Unix(),
	}); tErr == nil {
		relayURL = "/api/v1/media/direct/" + token
	}

	if s.uploadMode == objectstore.TransportProxy && relayURL != "" {
		relayHeaders := map[string]string{}
		if ct := strings.TrimSpace(in.ContentType); ct != "" {
			relayHeaders["Content-Type"] = ct
		}
		return objectstore.PresignGrant{
			URL:           relayURL,
			RelayURL:      relayURL,
			TransportMode: objectstore.TransportProxy,
			Method:        http.MethodPut,
			Headers:       relayHeaders,
			ExpiresAt:     expTime,
		}, nil
	}
	if s.uploadMode == objectstore.TransportDirect {
		return objectstore.PresignGrant{
			URL:           req.URL,
			TransportMode: objectstore.TransportDirect,
			Method:        req.Method,
			Headers:       signedHeaders,
			ExpiresAt:     expTime,
		}, nil
	}
	return objectstore.PresignGrant{
		URL:           req.URL,
		RelayURL:      relayURL,
		TransportMode: s.uploadMode,
		Method:        req.Method,
		Headers:       signedHeaders,
		ExpiresAt:     expTime,
	}, nil
}

func (s *Store) PresignGet(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.PresignGrant{}, err
	}
	if !objectstore.ValidObjectKey(in.Key) {
		return objectstore.PresignGrant{}, objectstore.ErrInvalidKey
	}
	if err := s.configured(); err != nil {
		return objectstore.PresignGrant{}, err
	}

	expires := normalizeTTL(in.Expires)
	input := &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(in.Key),
	}
	if ct := strings.TrimSpace(in.ContentType); ct != "" {
		input.ResponseContentType = aws.String(ct)
	}
	if cd := strings.TrimSpace(in.ContentDisposition); cd != "" {
		input.ResponseContentDisposition = aws.String(cd)
	}
	req, err := s.presigner.PresignGetObject(ctx, input, s3.WithPresignExpires(expires))
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	expTime := clock.Now(s.clock).UTC().Add(expires)
	var relayURL string
	if token, tErr := s.signRelayToken(localdriver.LocalTokenClaims{
		Action:      relayActionGet,
		Key:         in.Key,
		ContentType: strings.TrimSpace(in.ContentType),
		Disposition: strings.TrimSpace(in.ContentDisposition),
		ExpiresAt:   expTime.Unix(),
	}); tErr == nil {
		relayURL = "/api/v1/media/objects/" + token
	}
	if s.uploadMode == objectstore.TransportProxy && relayURL != "" {
		return objectstore.PresignGrant{
			URL:           relayURL,
			RelayURL:      relayURL,
			TransportMode: objectstore.TransportProxy,
			Method:        http.MethodGet,
			Headers:       map[string]string{},
			ExpiresAt:     expTime,
		}, nil
	}
	getURL := req.URL
	if s.publicBaseURL != "" {
		if rewritten, ok := rewritePublicObjectURL(s.publicBaseURL, in.Key); ok {
			getURL = rewritten
		}
	}
	return objectstore.PresignGrant{
		URL:           getURL,
		RelayURL:      relayURL,
		TransportMode: s.uploadMode,
		Method:        req.Method,
		Headers:       flattenSignedHeaders(req.SignedHeader),
		ExpiresAt:     expTime,
	}, nil
}

func (s *Store) InitMultipart(ctx context.Context, key, contentType string) (objectstore.MultipartInit, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.MultipartInit{}, err
	}
	if !objectstore.ValidObjectKey(key) {
		return objectstore.MultipartInit{}, objectstore.ErrInvalidKey
	}
	if err := s.configured(); err != nil {
		return objectstore.MultipartInit{}, err
	}

	input := &s3.CreateMultipartUploadInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}
	if ct := strings.TrimSpace(contentType); ct != "" {
		input.ContentType = aws.String(ct)
	}
	s.applyMultipartSSE(input)

	var out *s3.CreateMultipartUploadOutput
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		var callErr error
		out, callErr = s.client.CreateMultipartUpload(callCtx, input)
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	if err != nil {
		return objectstore.MultipartInit{}, err
	}
	return objectstore.MultipartInit{
		UploadID: aws.ToString(out.UploadId),
		Key:      key,
	}, nil
}

func (s *Store) PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32, expires time.Duration) (objectstore.PresignGrant, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.PresignGrant{}, err
	}
	if !objectstore.ValidObjectKey(key) {
		return objectstore.PresignGrant{}, objectstore.ErrInvalidKey
	}
	if strings.TrimSpace(uploadID) == "" || partNumber < 1 || partNumber > maxPartNumber {
		return objectstore.PresignGrant{}, errors.New("invalid multipart part parameters")
	}
	if err := s.configured(); err != nil {
		return objectstore.PresignGrant{}, err
	}

	ttl := normalizeTTL(expires)
	req, err := s.presigner.PresignUploadPart(ctx, &s3.UploadPartInput{
		Bucket:     aws.String(s.bucket),
		Key:        aws.String(key),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(partNumber),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	expTime := clock.Now(s.clock).UTC().Add(ttl)
	signedHeaders := flattenSignedHeaders(req.SignedHeader)

	var relayURL string
	if token, tErr := s.signRelayToken(localdriver.LocalTokenClaims{
		Action:     relayActionPart,
		Key:        key,
		UploadID:   uploadID,
		PartNumber: partNumber,
		ExpiresAt:  expTime.Unix(),
	}); tErr == nil {
		relayURL = "/api/v1/media/direct/" + token
	}

	if s.uploadMode == objectstore.TransportProxy && relayURL != "" {
		return objectstore.PresignGrant{
			URL:           relayURL,
			RelayURL:      relayURL,
			TransportMode: objectstore.TransportProxy,
			Method:        http.MethodPut,
			Headers:       map[string]string{},
			ExpiresAt:     expTime,
		}, nil
	}
	if s.uploadMode == objectstore.TransportDirect {
		return objectstore.PresignGrant{
			URL:           req.URL,
			TransportMode: objectstore.TransportDirect,
			Method:        req.Method,
			Headers:       signedHeaders,
			ExpiresAt:     expTime,
		}, nil
	}
	return objectstore.PresignGrant{
		URL:           req.URL,
		RelayURL:      relayURL,
		TransportMode: s.uploadMode,
		Method:        req.Method,
		Headers:       signedHeaders,
		ExpiresAt:     expTime,
	}, nil
}

func (s *Store) CompleteMultipart(ctx context.Context, key, uploadID string, parts []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return objectstore.ObjectInfo{}, err
	}
	if !objectstore.ValidObjectKey(key) {
		return objectstore.ObjectInfo{}, objectstore.ErrInvalidKey
	}
	if strings.TrimSpace(uploadID) == "" || len(parts) == 0 {
		return objectstore.ObjectInfo{}, errors.New("invalid multipart completion parameters")
	}
	if err := s.configured(); err != nil {
		return objectstore.ObjectInfo{}, err
	}

	ordered := slices.Clone(parts)
	slices.SortFunc(ordered, func(a, b objectstore.CompletedPart) int {
		if a.PartNumber < b.PartNumber {
			return -1
		}
		if a.PartNumber > b.PartNumber {
			return 1
		}
		return 0
	})
	s3Parts := make([]types.CompletedPart, 0, len(ordered))
	for i, part := range ordered {
		if part.PartNumber < 1 || part.PartNumber > maxPartNumber {
			return objectstore.ObjectInfo{}, errors.New("invalid multipart part number")
		}
		if i > 0 && ordered[i-1].PartNumber == part.PartNumber {
			return objectstore.ObjectInfo{}, errors.New("duplicate multipart part number")
		}
		etag := strings.TrimSpace(part.ETag)
		s3Parts = append(s3Parts, types.CompletedPart{
			PartNumber: aws.Int32(part.PartNumber),
			ETag:       aws.String(etag),
		})
	}

	var out *s3.CompleteMultipartUploadOutput
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		var callErr error
		out, callErr = s.client.CompleteMultipartUpload(callCtx, &s3.CompleteMultipartUploadInput{
			Bucket:   aws.String(s.bucket),
			Key:      aws.String(key),
			UploadId: aws.String(uploadID),
			MultipartUpload: &types.CompletedMultipartUpload{
				Parts: s3Parts,
			},
		})
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}

	return objectstore.ObjectInfo{
		Key:          key,
		ETag:         trimETag(aws.ToString(out.ETag)),
		LastModified: clock.Now(s.clock).UTC(),
	}, nil
}

func (s *Store) AbortMultipart(ctx context.Context, key, uploadID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !objectstore.ValidObjectKey(key) {
		return objectstore.ErrInvalidKey
	}
	if strings.TrimSpace(uploadID) == "" {
		return errors.New("invalid multipart upload id")
	}
	if err := s.configured(); err != nil {
		return err
	}

	return s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		_, callErr := s.client.AbortMultipartUpload(callCtx, &s3.AbortMultipartUploadInput{
			Bucket:   aws.String(s.bucket),
			Key:      aws.String(key),
			UploadId: aws.String(uploadID),
		})
		mapped, failed := mapS3Error(callErr)
		if errors.Is(mapped, objectstore.ErrNotFound) {
			return false, nil
		}
		return failed, mapped
	})
}

func (s *Store) ListMultipartParts(ctx context.Context, key, uploadID string) ([]objectstore.UploadedPart, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !objectstore.ValidObjectKey(key) {
		return nil, objectstore.ErrInvalidKey
	}
	if strings.TrimSpace(uploadID) == "" {
		return nil, errors.New("invalid multipart upload id")
	}
	if err := s.configured(); err != nil {
		return nil, err
	}

	var parts []objectstore.UploadedPart
	var marker *string
	for page := 0; page < 12; page++ {
		var out *s3.ListPartsOutput
		err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
			var callErr error
			out, callErr = s.client.ListParts(callCtx, &s3.ListPartsInput{
				Bucket:           aws.String(s.bucket),
				Key:              aws.String(key),
				UploadId:         aws.String(uploadID),
				MaxParts:         aws.Int32(1000),
				PartNumberMarker: marker,
			})
			mapped, failed := mapS3Error(callErr)
			return failed, mapped
		})
		if err != nil {
			return nil, err
		}
		for _, p := range out.Parts {
			pn := aws.ToInt32(p.PartNumber)
			if pn < 1 || pn > maxPartNumber {
				continue
			}
			parts = append(parts, objectstore.UploadedPart{
				PartNumber: pn,
				ETag:       trimETag(aws.ToString(p.ETag)),
				Size:       aws.ToInt64(p.Size),
			})
		}
		if !aws.ToBool(out.IsTruncated) || aws.ToString(out.NextPartNumberMarker) == "" {
			break
		}
		marker = out.NextPartNumberMarker
	}
	slices.SortFunc(parts, func(a, b objectstore.UploadedPart) int {
		if a.PartNumber < b.PartNumber {
			return -1
		}
		if a.PartNumber > b.PartNumber {
			return 1
		}
		return 0
	})
	return parts, nil
}

func normalizeTTL(d time.Duration) time.Duration {
	if d <= 0 {
		return defaultPresignTTL
	}
	return d
}

func (s *Store) applyPutSSE(in *s3.PutObjectInput) {
	switch strings.ToLower(s.sse) {
	case "aes256", "s3":
		in.ServerSideEncryption = types.ServerSideEncryptionAes256
	case "aws:kms", "kms":
		in.ServerSideEncryption = types.ServerSideEncryptionAwsKms
		if s.sseKMSKeyID != "" {
			in.SSEKMSKeyId = aws.String(s.sseKMSKeyID)
		}
	}
}

func (s *Store) applyMultipartSSE(in *s3.CreateMultipartUploadInput) {
	switch strings.ToLower(s.sse) {
	case "aes256", "s3":
		in.ServerSideEncryption = types.ServerSideEncryptionAes256
	case "aws:kms", "kms":
		in.ServerSideEncryption = types.ServerSideEncryptionAwsKms
		if s.sseKMSKeyID != "" {
			in.SSEKMSKeyId = aws.String(s.sseKMSKeyID)
		}
	}
}

func rewritePublicObjectURL(publicBase, key string) (string, bool) {
	u, err := url.Parse(publicBase)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	escapedSegments := strings.Split(key, "/")
	for i, seg := range escapedSegments {
		escapedSegments[i] = url.PathEscape(seg)
	}
	return strings.TrimRight(publicBase, "/") + "/" + strings.Join(escapedSegments, "/"), true
}

func trimETag(etag string) string {
	return strings.Trim(strings.TrimSpace(etag), `"`)
}

func flattenSignedHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vals := range h {
		if strings.EqualFold(k, "Host") || len(vals) == 0 {
			continue
		}
		out[k] = strings.Join(vals, ",")
	}
	return out
}

func formatRangeHeader(start, end *int64) (string, error) {
	switch {
	case start != nil && end != nil:
		if *start < 0 || *end < *start {
			return "", errors.New("invalid byte range")
		}
		return fmt.Sprintf("bytes=%d-%d", *start, *end), nil
	case start != nil:
		if *start < 0 {
			return "", errors.New("invalid byte range")
		}
		return fmt.Sprintf("bytes=%d-", *start), nil
	case end != nil:
		if *end < 0 {
			return "", errors.New("invalid byte range")
		}
		return fmt.Sprintf("bytes=0-%d", *end), nil
	default:
		return "", nil
	}
}

func mapS3Error(err error) (error, bool) {
	if err == nil {
		return nil, false
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled, false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded, true
	}

	var noSuchKey *types.NoSuchKey
	var notFound *types.NotFound
	if errors.As(err, &noSuchKey) || errors.As(err, &notFound) {
		return objectstore.ErrNotFound, false
	}

	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) {
		status := respErr.HTTPStatusCode()
		if status == http.StatusNotFound {
			return objectstore.ErrNotFound, false
		}
		if status >= 400 && status < 500 && status != http.StatusTooManyRequests && status != http.StatusRequestTimeout {
			return fmt.Errorf("%w: http %d", objectstore.ErrUnavailable, status), false
		}
		return transport.HTTPFailure(err, objectstore.ErrUnavailable), true
	}

	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound", "NoSuchUpload":
			return objectstore.ErrNotFound, false
		}
	}
	return transport.HTTPFailure(err, objectstore.ErrUnavailable), true
}

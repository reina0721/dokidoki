package s3driver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/localdriver"
)

const (
	relayActionPut     = "put"
	relayActionGet     = "get"
	relayActionPart    = "part"
	maxRelayTokenBytes = 4096
	maxBufferedPartCap = 256 << 20 // 256 MiB safety ceiling when Content-Length is omitted
)

var (
	ErrInvalidRelayToken = errors.New("invalid object storage relay token")
	ErrRelayTokenExpired = errors.New("object storage relay token expired")
	ErrRelaySizeExceeded = errors.New("relay upload exceeds maximum allowed bytes")
)

type relayWireClaims struct {
	Action      string `json:"a"`
	Key         string `json:"k"`
	UploadID    string `json:"u,omitempty"`
	ContentType string `json:"ct,omitempty"`
	Disposition string `json:"cd,omitempty"`
	PartNumber  int32  `json:"pn,omitempty"`
	MaxBytes    int64  `json:"mb,omitempty"`
	ExpiresAt   int64  `json:"exp"`
}

func deriveRelayKey(explicitSecret, endpoint, bucket, accessKeyID, secretAccessKey string) []byte {
	if trimmed := strings.TrimSpace(explicitSecret); trimmed != "" {
		if decoded, err := hex.DecodeString(trimmed); err == nil && len(decoded) >= 32 {
			return decoded
		}
		sum := sha256.Sum256([]byte("dokidoki-s3-explicit-relay:" + trimmed))
		return sum[:]
	}
	if accessKeyID == "" && secretAccessKey == "" {
		return nil
	}
	mac := hmac.New(sha256.New, []byte("dokidoki-s3-stateless-relay-v1:"+secretAccessKey))
	_, _ = mac.Write([]byte(strings.TrimSpace(endpoint) + "\x00" + strings.TrimSpace(bucket) + "\x00" + strings.TrimSpace(accessKeyID)))
	return mac.Sum(nil)
}

func (s *Store) signRelayToken(claims localdriver.LocalTokenClaims) (string, error) {
	if len(s.relayKey) == 0 {
		return "", objectstore.ErrUnavailable
	}
	raw, err := json.Marshal(relayWireClaims{
		Action:      claims.Action,
		Key:         claims.Key,
		UploadID:    claims.UploadID,
		ContentType: claims.ContentType,
		Disposition: claims.Disposition,
		PartNumber:  claims.PartNumber,
		MaxBytes:    claims.MaxBytes,
		ExpiresAt:   claims.ExpiresAt,
	})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	h := hmac.New(sha256.New, s.relayKey)
	_, _ = h.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(h.Sum(nil))
	return payload + "." + sig, nil
}

// VerifyToken validates a stateless HMAC-signed same-origin relay token for this S3 store.
func (s *Store) VerifyToken(token string, now time.Time) (localdriver.LocalTokenClaims, error) {
	if err := s.configured(); err != nil || len(s.relayKey) == 0 {
		return localdriver.LocalTokenClaims{}, objectstore.ErrUnavailable
	}
	if len(token) == 0 || len(token) > maxRelayTokenBytes {
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	if now.IsZero() {
		now = clock.Now(s.clock)
	}
	payload, sigB64, ok := strings.Cut(token, ".")
	if !ok || payload == "" || sigB64 == "" || strings.Contains(sigB64, ".") {
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil || len(gotSig) != sha256.Size {
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	h := hmac.New(sha256.New, s.relayKey)
	_, _ = h.Write([]byte(payload))
	if !hmac.Equal(gotSig, h.Sum(nil)) {
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	var wire relayWireClaims
	if err := json.Unmarshal(raw, &wire); err != nil {
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	claims := localdriver.LocalTokenClaims{
		Action:      wire.Action,
		Key:         wire.Key,
		UploadID:    wire.UploadID,
		ContentType: wire.ContentType,
		Disposition: wire.Disposition,
		PartNumber:  wire.PartNumber,
		MaxBytes:    wire.MaxBytes,
		ExpiresAt:   wire.ExpiresAt,
	}
	if !objectstore.ValidObjectKey(claims.Key) || claims.MaxBytes < 0 {
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	switch claims.Action {
	case relayActionPut, relayActionGet:
	case relayActionPart:
		if strings.TrimSpace(claims.UploadID) == "" || claims.PartNumber < 1 || claims.PartNumber > maxPartNumber {
			return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
		}
	default:
		return localdriver.LocalTokenClaims{}, ErrInvalidRelayToken
	}
	if claims.ExpiresAt <= 0 || now.UTC().Unix() > claims.ExpiresAt {
		return localdriver.LocalTokenClaims{}, ErrRelayTokenExpired
	}
	return claims, nil
}

// VerifyDownload validates an expiring download relay token and returns object metadata hints.
func (s *Store) VerifyDownload(token string) (key, contentType, disposition string, err error) {
	claims, err := s.VerifyToken(token, clock.Now(s.clock))
	if err != nil {
		return "", "", "", err
	}
	if claims.Action != relayActionGet {
		return "", "", "", ErrInvalidRelayToken
	}
	return claims.Key, claims.ContentType, claims.Disposition, nil
}

// VerifyAndWriteUpload streams an incoming HTTP upload or multipart chunk directly to S3/RustFS/R2/MinIO
// so same-origin relay ("proxy") and automatic CORS/mixed-content fallback ("auto") work seamlessly.
func (s *Store) VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (etag string, written int64, err error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	if r == nil {
		return "", 0, errors.New("upload body reader is required")
	}
	claims, err := s.VerifyToken(token, clock.Now(s.clock))
	if err != nil {
		return "", 0, err
	}
	if claims.MaxBytes > 0 && size > claims.MaxBytes {
		return "", 0, ErrRelaySizeExceeded
	}

	body, exactLen, err := prepareSeekableUploadBody(r, size, claims.MaxBytes)
	if err != nil {
		return "", 0, err
	}

	switch claims.Action {
	case relayActionPut:
		info, err := s.PutObject(ctx, objectstore.PutInput{
			Key:         claims.Key,
			Body:        body,
			Size:        exactLen,
			ContentType: claims.ContentType,
		})
		if err != nil {
			return "", 0, err
		}
		return info.ETag, exactLen, nil
	case relayActionPart:
		partETag, err := s.UploadPartStream(ctx, claims.Key, claims.UploadID, claims.PartNumber, body, exactLen)
		if err != nil {
			return "", 0, err
		}
		return partETag, exactLen, nil
	default:
		return "", 0, ErrInvalidRelayToken
	}
}

// PutMultipartPart uploads a single multipart part stream directly to the S3 backend.
func (s *Store) PutMultipartPart(ctx context.Context, key, uploadID string, partNumber int32, r io.Reader) (string, error) {
	body, exactLen, err := prepareSeekableUploadBody(r, -1, maxBufferedPartCap)
	if err != nil {
		return "", err
	}
	return s.UploadPartStream(ctx, key, uploadID, partNumber, body, exactLen)
}

// UploadPartStream executes s3.UploadPart on the S3-compatible server and returns the normalized ETag.
func (s *Store) UploadPartStream(ctx context.Context, key, uploadID string, partNumber int32, body io.Reader, size int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !objectstore.ValidObjectKey(key) {
		return "", objectstore.ErrInvalidKey
	}
	if strings.TrimSpace(uploadID) == "" || partNumber < 1 || partNumber > maxPartNumber {
		return "", errors.New("invalid multipart part parameters")
	}
	if err := s.configured(); err != nil {
		return "", err
	}
	var reader io.Reader = body
	exactLen := size
	if _, ok := body.(io.ReadSeeker); !ok {
		buf, n, err := prepareSeekableUploadBody(body, size, maxBufferedPartCap)
		if err != nil {
			return "", err
		}
		reader = buf
		exactLen = n
	}

	in := &s3.UploadPartInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		UploadId:      aws.String(uploadID),
		PartNumber:    aws.Int32(partNumber),
		Body:          reader,
		ContentLength: aws.Int64(exactLen),
	}
	var out *s3.UploadPartOutput
	err := s.runGated(ctx, func(callCtx context.Context) (bool, error) {
		var callErr error
		out, callErr = s.client.UploadPart(callCtx, in)
		mapped, failed := mapS3Error(callErr)
		return failed, mapped
	})
	if err != nil {
		return "", err
	}
	return trimETag(aws.ToString(out.ETag)), nil
}

func prepareSeekableUploadBody(r io.Reader, declaredSize, maxAllowed int64) (io.ReadSeeker, int64, error) {
	capBytes := int64(maxBufferedPartCap)
	if maxAllowed > 0 && maxAllowed < capBytes {
		capBytes = maxAllowed
	}
	if declaredSize > 0 && maxAllowed > 0 && declaredSize > maxAllowed {
		return nil, 0, ErrRelaySizeExceeded
	}
	limited := io.LimitReader(r, capBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, 0, err
	}
	if int64(len(data)) > capBytes {
		return nil, 0, ErrRelaySizeExceeded
	}
	return bytes.NewReader(data), int64(len(data)), nil
}

package s3driver_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/s3driver"
)

func TestRustFSPathStyleAutoCreateBucketAndSameOriginRelay(t *testing.T) {
	var (
		mu            sync.Mutex
		bucketCreated bool
		objects       = map[string][]byte{}
		sawPathStyle  bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		if strings.HasPrefix(r.URL.Path, "/dokidoki") {
			sawPathStyle = true
		}
		switch {
		case r.Method == http.MethodHead && r.URL.Path == "/dokidoki":
			if !bucketCreated {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodPut && r.URL.Path == "/dokidoki":
			bucketCreated = true
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/dokidoki/"):
			key := strings.TrimPrefix(r.URL.Path, "/dokidoki/")
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(r.Body)
			objects[key] = buf.Bytes()
			w.Header().Set("ETag", `"rustfs-etag-1"`)
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/dokidoki/"):
			key := strings.TrimPrefix(r.URL.Path, "/dokidoki/")
			body, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("ETag", `"rustfs-etag-1"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	if !config.ShouldDefaultPathStyle("s3", "http://nat1.materiallib.com:9000") {
		t.Fatal("expected custom NAT port endpoint http://nat1.materiallib.com:9000 to auto-enable PathStyle")
	}

	st := s3driver.New(s3driver.Options{
		Endpoint:         srv.URL,
		Region:           "auto",
		Bucket:           "dokidoki",
		AccessKeyID:      "xto57To91U3MUvmlcqmL",
		SecretAccessKey:  "test-secret-key",
		PathStyle:        true,
		AutoCreateBucket: true,
		UploadMode:       "auto",
		HTTPClient:       srv.Client(),
	})

	// 1. DiagnoseProbe auto-creates missing bucket over Path-Style and reports ProbeStageReady.
	diag := st.DiagnoseProbe(context.Background())
	if !diag.Reachable || diag.Stage != storage.ProbeStageReady || !diag.BucketCreated {
		t.Fatalf("DiagnoseProbe failed: %+v", diag)
	}
	if !sawPathStyle || !bucketCreated {
		t.Fatalf("expected Path-Style HeadBucket + AutoCreateBucket, sawPathStyle=%v bucketCreated=%v", sawPathStyle, bucketCreated)
	}

	// 2. PresignPut issues BOTH direct presigned URL and stateless HMAC same-origin relay URL.
	grant, err := st.PresignPut(context.Background(), s3driverPresignInput("videos/demo.mp4", "video/mp4"))
	if err != nil {
		t.Fatalf("PresignPut: %v", err)
	}
	if !strings.HasPrefix(grant.RelayURL, "/api/v1/media/direct/") {
		t.Fatalf("expected same-origin RelayURL, got %q", grant.RelayURL)
	}

	// 3. Execute same-origin streaming PUT through st.VerifyAndWriteUpload (simulating browser CORS fallback).
	token := strings.TrimPrefix(grant.RelayURL, "/api/v1/media/direct/")
	payload := []byte("hello-rustfs-stream")
	etag, written, err := st.VerifyAndWriteUpload(context.Background(), token, bytes.NewReader(payload), int64(len(payload)))
	if err != nil || written != int64(len(payload)) || etag != "rustfs-etag-1" {
		t.Fatalf("unexpected relay PUT result: etag=%q written=%d err=%v", etag, written, err)
	}

	// 4. Verify proxy delivery mode issues /api/v1/media/objects/{token} and streams back cleanly.
	proxySt := s3driver.New(s3driver.Options{
		Endpoint:        srv.URL,
		Region:          "auto",
		Bucket:          "dokidoki",
		AccessKeyID:     "xto57To91U3MUvmlcqmL",
		SecretAccessKey: "test-secret-key",
		PathStyle:       true,
		UploadMode:      "proxy",
		HTTPClient:      srv.Client(),
	})
	getGrant, err := proxySt.PresignGet(context.Background(), s3driverPresignInput("videos/demo.mp4", ""))
	if err != nil {
		t.Fatalf("PresignGet proxy: %v", err)
	}
	if !strings.HasPrefix(getGrant.URL, "/api/v1/media/objects/") {
		t.Fatalf("expected proxy PresignGet URL to use same-origin /api/v1/media/objects/, got %q", getGrant.URL)
	}
	getToken := strings.TrimPrefix(getGrant.URL, "/api/v1/media/objects/")
	dlKey, _, _, err := proxySt.VerifyDownload(getToken)
	if err != nil || dlKey != "videos/demo.mp4" {
		t.Fatalf("VerifyDownload failed: key=%q err=%v", dlKey, err)
	}
	gotObj, err := proxySt.GetObject(context.Background(), objectstore.GetInput{Key: dlKey})
	if err != nil {
		t.Fatalf("GetObject proxy: %v", err)
	}
	defer func() {
		// Read-only test response body closed on exit.
		_ = gotObj.Body.Close()
	}()
	gotBytes, err := io.ReadAll(gotObj.Body)
	if err != nil || string(gotBytes) != "hello-rustfs-stream" {
		t.Fatalf("unexpected proxy GET body: %q err=%v", string(gotBytes), err)
	}
}

func s3driverPresignInput(key, ct string) objectstore.PresignInput {
	return objectstore.PresignInput{
		Key:         key,
		Expires:     10 * time.Minute,
		ContentType: ct,
	}
}

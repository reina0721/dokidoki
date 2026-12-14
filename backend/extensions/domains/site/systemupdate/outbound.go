package systemupdate

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/control"
)

const maxOutboundDrainBytes = 4096

// SafeHTTPClient structurally matches outboundhttp.safe-client@1 without cross-leaf imports.
type SafeHTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

func adaptSafeHTTPPoster(client SafeHTTPClient) control.HTTPPoster {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, targetURL string, headers map[string]string, body []byte, timeout time.Duration) (int, error) {
		reqCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(body))
		if err != nil {
			return 0, err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		// Drain bounded response body so keep-alive connections return cleanly to pool.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxOutboundDrainBytes))
		// Closing outbound response body after status read requires no error handling.
		_ = resp.Body.Close()
		return resp.StatusCode, nil
	}
}

func adaptSafeHTTPGetter(client SafeHTTPClient) control.HTTPGetter {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, targetURL string, maxBytes int64, timeout time.Duration) (int, []byte, error) {
		reqCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
		if err != nil {
			return 0, nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		limit := maxBytes
		if limit <= 0 {
			limit = maxOutboundDrainBytes
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, limit))
		// Closing outbound probe response body after bounded read requires no error handling.
		_ = resp.Body.Close()
		if readErr != nil {
			return 0, nil, readErr
		}
		return resp.StatusCode, raw, nil
	}
}

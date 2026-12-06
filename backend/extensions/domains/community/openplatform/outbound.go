package openplatform

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
)

const maxOutboundRespSnippetBytes = 2048

// SafeHTTPClient structurally matches outboundhttp.safe-client@1 without cross-leaf imports.
type SafeHTTPClient interface {
	Do(*http.Request) (*http.Response, error)
	Fetch(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (statusCode int, finalURL string, body []byte, err error)
}

// adaptSafeHTTPPoster wraps an anti-SSRF SafeHTTPClient into a pure transport-free api.HTTPPoster.
func adaptSafeHTTPPoster(client SafeHTTPClient) api.HTTPPoster {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, targetURL string, headers map[string]string, body []byte, timeout time.Duration) (int, string, error) {
		reqCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(body))
		if err != nil {
			return 0, "", err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer func() {
			// Outbound response body was bounded-read; closing releases connection back to pool.
			_ = resp.Body.Close()
		}()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxOutboundRespSnippetBytes))
		return resp.StatusCode, strings.TrimSpace(string(raw)), nil
	}
}

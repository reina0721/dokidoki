package systemupdate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/control"
)

const (
	maxOutboundDrainBytes         = 4096
	defaultOperatorRequestTimeout = 30 * time.Second
)

var (
	errBlockedOperatorAddress = errors.New("outbound target address is blocked by cloud metadata safety policy")
	errDisallowedTargetScheme = errors.New("outbound target URL must use http or https without embedded credentials")

	ipv4ThisNetPrefix     = netip.MustParsePrefix("0.0.0.0/8")
	ipv4Broadcast         = netip.MustParseAddr("255.255.255.255")
	cloudMetadataV6Addr   = netip.MustParseAddr("fd00:ec2::254")
	cloudMetadataV6Prefix = netip.MustParsePrefix("fd00:ec2::/32")
)

// SafeHTTPClient structurally matches outboundhttp.safe-client@1 without cross-leaf imports.
type SafeHTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

type publicOnlySafeClientMarker interface {
	DoNoRedirect(*http.Request) (*http.Response, error)
}

// isAllowedOperatorTargetAddr permits operator-configured public, RFC1918 private,
// Tailscale/CGNAT (100.64.0.0/10), IPv6 ULA, and loopback cluster targets while hard-blocking
// cloud instance metadata endpoints (169.254.169.254 / 169.254.0.0/16, fd00:ec2::254, fe80::/10)
// and invalid unspecified/broadcast/multicast addresses.
func isAllowedOperatorTargetAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	u := addr.Unmap()
	if u.IsUnspecified() || u.IsMulticast() || u.IsLinkLocalMulticast() || u.IsLinkLocalUnicast() {
		return false
	}
	if u.Is4() && (u == ipv4Broadcast || ipv4ThisNetPrefix.Contains(u)) {
		return false
	}
	if u.Is6() && (u == cloudMetadataV6Addr || cloudMetadataV6Prefix.Contains(u)) {
		return false
	}
	return true
}

func isBlockedMetadataHostname(hostname string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hostname)), ".")
	switch h {
	case "metadata.google.internal", "metadata", "instance-data", "instance-data.ec2.internal":
		return true
	default:
		return false
	}
}

func checkOperatorTargetHost(ctx context.Context, hostport string) error {
	hostname := strings.TrimSpace(hostport)
	if h, _, err := net.SplitHostPort(hostname); err == nil {
		hostname = h
	}
	hostname = strings.TrimPrefix(strings.TrimSuffix(hostname, "]"), "[")
	if hostname == "" {
		return errBlockedOperatorAddress
	}
	if isBlockedMetadataHostname(hostname) {
		return errBlockedOperatorAddress
	}
	if ip, err := netip.ParseAddr(hostname); err == nil {
		if !isAllowedOperatorTargetAddr(ip) {
			return errBlockedOperatorAddress
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", hostname)
	if err != nil {
		return err
	}
	if len(addrs) == 0 {
		return errBlockedOperatorAddress
	}
	for _, ip := range addrs {
		if !isAllowedOperatorTargetAddr(ip) {
			return errBlockedOperatorAddress
		}
	}
	return nil
}

type operatorTargetRoundTripper struct {
	next http.RoundTripper
}

func (rt operatorTargetRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil || req.URL.User != nil || req.URL.Host == "" {
		if req != nil && req.Body != nil {
			// Request rejected prior to network dispatch; close body to release caller buffer.
			_ = req.Body.Close()
		}
		return nil, errDisallowedTargetScheme
	}
	scheme := strings.ToLower(req.URL.Scheme)
	if scheme != "http" && scheme != "https" {
		if req.Body != nil {
			// Unsupported scheme rejected prior to network dispatch; close body cleanly.
			_ = req.Body.Close()
		}
		return nil, errDisallowedTargetScheme
	}
	if err := checkOperatorTargetHost(req.Context(), req.URL.Host); err != nil {
		if req.Body != nil {
			// Metadata/blocked host rejected prior to dial; close body cleanly.
			_ = req.Body.Close()
		}
		return nil, err
	}
	return rt.next.RoundTrip(req)
}

func newOperatorTargetHTTPClient() (*http.Client, func()) {
	var tr *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = base.Clone()
	} else {
		tr = &http.Transport{}
	}
	tr.MaxIdleConns = 32
	tr.MaxIdleConnsPerHost = 8
	tr.MaxConnsPerHost = 16
	tr.IdleConnTimeout = 60 * time.Second
	tr.TLSHandshakeTimeout = 10 * time.Second
	tr.ExpectContinueTimeout = 1 * time.Second
	tr.ResponseHeaderTimeout = 0 // Governed per request by WebhookTimeoutSeconds context deadline.
	dialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !isAllowedOperatorTargetAddr(ap.Addr()) {
				return errBlockedOperatorAddress
			}
			return nil
		},
	}
	tr.DialContext = dialer.DialContext

	client := &http.Client{
		Transport: operatorTargetRoundTripper{next: tr},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client, tr.CloseIdleConnections
}

func resolveOperatorHTTPClient(injected SafeHTTPClient) (SafeHTTPClient, func()) {
	if injected != nil {
		if _, isPublicOnly := injected.(publicOnlySafeClientMarker); !isPublicOnly {
			return injected, nil
		}
	}
	return newOperatorTargetHTTPClient()
}

func adaptSafeHTTPPoster(client SafeHTTPClient) control.HTTPPoster {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, targetURL string, headers map[string]string, body []byte, timeout time.Duration) (int, error) {
		reqCtx := ctx
		var cancel context.CancelFunc
		effTimeout := timeout
		if effTimeout <= 0 {
			if _, hasDeadline := ctx.Deadline(); !hasDeadline {
				effTimeout = defaultOperatorRequestTimeout
			}
		}
		if effTimeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, effTimeout)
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
		effTimeout := timeout
		if effTimeout <= 0 {
			if _, hasDeadline := ctx.Deadline(); !hasDeadline {
				effTimeout = defaultOperatorRequestTimeout
			}
		}
		if effTimeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, effTimeout)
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

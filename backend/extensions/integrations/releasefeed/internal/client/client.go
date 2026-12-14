package client

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const (
	maxMetadataBytes = 4 << 20 // 4 MiB ceiling for JSON index/manifest and signature documents
	maxRedirects     = 5
)

type resettableWriter interface {
	io.Writer
	Seek(offset int64, whence int) (int64, error)
	Truncate(size int64) error
}

type compiledState struct {
	settings Settings
	http     *http.Client
}

func buildState(s Settings, borrowed *http.Client) *compiledState {
	if s.MaxBundleBytes <= 0 {
		s.MaxBundleBytes = DefaultMaxBundleBytes
	}
	if s.PerURLRetryAttempts < 1 {
		s.PerURLRetryAttempts = DefaultPerURLRetryAttempts
	}
	var guarded *http.Client
	if borrowed != nil {
		allowInsecure := s.AllowInsecureHTTP
		rt := wrapSSRFRoundTripper(borrowed.Transport, s.AllowedCIDRs, allowInsecure)
		guarded = &http.Client{
			Transport: rt,
			Timeout:   borrowed.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= maxRedirects {
					return release.NewError(release.ErrUpstreamUnavailable, "too many redirects")
				}
				if req.URL.Scheme != "https" && !(allowInsecure && req.URL.Scheme == "http") {
					return release.NewError(release.ErrInvalidEndpoint, "redirect downgraded scheme")
				}
				// Strip Authorization immediately whenever a redirect crosses out of the initial request origin.
				if len(via) > 0 && !release.SameOrigin(via[0].URL.String(), req.URL.String()) {
					req.Header.Del("Authorization")
				}
				return nil
			},
		}
	}
	return &compiledState{
		settings: s,
		http:     guarded,
	}
}

type Client struct {
	base     Settings
	borrowed *http.Client
	clock    clock.Source
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[DynamicSettings]
	liveSnap bool
	state    atomic.Pointer[compiledState]
}

func New(s Settings, borrowed *http.Client, clk clock.Source, gate dependency.Gate) *Client {
	if s.MaxBundleBytes <= 0 {
		s.MaxBundleBytes = DefaultMaxBundleBytes
	}
	if s.PerURLRetryAttempts < 1 {
		s.PerURLRetryAttempts = DefaultPerURLRetryAttempts
	}
	c := &Client{
		base:     s,
		borrowed: borrowed,
		clock:    clk,
		gate:     gate,
	}
	c.state.Store(buildState(s, borrowed))
	return c
}

func (c *Client) WithRuntimeCfg(reader runtimecfg.Reader) *Client {
	c.reader = reader
	if reader == nil {
		return c
	}
	_, c.liveSnap = reader.(runtimecfg.SnapshotProvider)
	c.snap = runtimecfg.NewSnapshot(reader, Namespace, c.base.Dynamic())
	if c.liveSnap {
		c.state.Store(buildState(applyDynamic(c.base, c.snap.Get()), c.borrowed))
		c.snap.Watch(func(_, next DynamicSettings) {
			c.state.Store(buildState(applyDynamic(c.base, next), c.borrowed))
		})
	}
	return c
}

func (c *Client) activeState(ctx context.Context) *compiledState {
	if c.reader != nil && !c.liveSnap {
		if ctx == nil {
			ctx = context.Background()
		}
		if loaded, _, err := runtimecfg.Load(ctx, c.reader, Namespace, c.base.Dynamic()); err == nil {
			next := buildState(applyDynamic(c.base, loaded), c.borrowed)
			c.state.Store(next)
			return next
		}
	}
	return c.state.Load()
}

func (c *Client) TrustedKeyIDs() []string {
	st := c.activeState(context.Background())
	ids := make([]string, 0, len(st.settings.TrustedKeys))
	for _, k := range st.settings.TrustedKeys {
		ids = append(ids, k.ID)
	}
	return ids
}

func (c *Client) DefaultFeedURL() string {
	return c.activeState(context.Background()).settings.DefaultFeedURL
}

func (c *Client) now() time.Time {
	if c.clock != nil {
		return c.clock.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *Client) ResolveResourceURLs(ctx context.Context, effectiveDocURL, schemaBaseURL string, res release.ResourceSpec) ([]string, error) {
	st := c.activeState(ctx)
	return release.ResolveCandidateURIs(effectiveDocURL, schemaBaseURL, res.URL, res.URLs, st.settings.AllowInsecureHTTP)
}

func (c *Client) FetchIndex(ctx context.Context, ep release.Endpoint) (out release.VerifiedIndex, opErr error) {
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if !release.ValidChannelName(ep.Channel) {
		return out, release.NewError(release.ErrInvalidEndpoint, "invalid channel name")
	}
	st := c.activeState(ctx)
	entryURL, httpClient, err := c.prepareEndpoint(st, ep)
	if err != nil {
		return out, err
	}

	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		return out, classifyGateErr(err)
	}
	defer func() {
		finish(isUpstreamFailure(opErr, parent))
	}()

	rawJSON, finalIndexURL, err := c.fetchBoundedBytes(ctx, httpClient, ep, entryURL, entryURL, maxMetadataBytes)
	if err != nil {
		return out, err
	}
	idx, err := release.ParseAndValidateUpdateIndex(rawJSON, ep.Channel, c.now(), ep.MinSequence, ep.RequireExpiry)
	if err != nil {
		return out, err
	}

	var detachedSig []byte
	if idx.Signature == nil && strings.TrimSpace(idx.SignatureURL) != "" {
		sigURL, resolveErr := release.ResolveURI(finalIndexURL, idx.BaseURL, idx.SignatureURL, st.settings.AllowInsecureHTTP)
		if resolveErr != nil {
			return out, resolveErr
		}
		detachedSig, _, err = c.fetchBoundedBytes(ctx, httpClient, ep, entryURL, sigURL, maxMetadataBytes)
		if err != nil {
			if kind, _ := release.ClassifyError(err); kind == release.ErrArtifactNotFound {
				return out, release.NewError(release.ErrUntrustedSignature, "missing external index signature")
			}
			return out, err
		}
	}
	matchedID, err := release.VerifyUpdateIndex(st.settings.TrustedKeys, idx, rawJSON, detachedSig)
	if err != nil {
		return out, err
	}

	ch := idx.Channels[ep.Channel]
	releases := ch.Releases
	latestVer := ch.LatestVersion
	effectiveDocURL := finalIndexURL
	effectiveBase := idx.BaseURL

	if len(releases) == 0 && strings.TrimSpace(ch.ManifestURL) != "" {
		mURL, resolveErr := release.ResolveURI(finalIndexURL, idx.BaseURL, ch.ManifestURL, st.settings.AllowInsecureHTTP)
		if resolveErr != nil {
			return out, resolveErr
		}
		limit := int64(maxMetadataBytes)
		if ch.Bytes > 0 {
			if ch.Bytes > maxMetadataBytes {
				return out, release.NewError(release.ErrInvalidContract, "channel manifest exceeds metadata byte ceiling")
			}
			limit = ch.Bytes
		}
		cmRaw, cmFinalURL, fetchErr := c.fetchBoundedBytes(ctx, httpClient, ep, entryURL, mURL, limit)
		if fetchErr != nil {
			return out, fetchErr
		}
		if ch.Bytes > 0 && int64(len(cmRaw)) != ch.Bytes {
			return out, release.NewError(release.ErrInvalidContract, "channel manifest byte length mismatch")
		}
		if ch.SHA256 != "" {
			wantHex, ok := release.ParseSHA256Digest(ch.SHA256)
			if !ok || sha256Hex(cmRaw) != wantHex {
				return out, release.NewError(release.ErrInvalidContract, "channel manifest SHA-256 mismatch")
			}
		}
		cm, parseErr := release.ParseAndValidateChannelManifest(cmRaw, ep.Channel)
		if parseErr != nil {
			return out, parseErr
		}
		var cmDetachedSig []byte
		sigRef := strings.TrimSpace(cm.SignatureURL)
		if sigRef == "" {
			sigRef = strings.TrimSpace(ch.SignatureURL)
		}
		cmBase := cm.BaseURL
		if cmBase == "" {
			cmBase = idx.BaseURL
		}
		if cm.Signature == nil && sigRef != "" {
			cmSigURL, sigResErr := release.ResolveURI(cmFinalURL, cmBase, sigRef, st.settings.AllowInsecureHTTP)
			if sigResErr != nil {
				return out, sigResErr
			}
			cmDetachedSig, _, err = c.fetchBoundedBytes(ctx, httpClient, ep, entryURL, cmSigURL, maxMetadataBytes)
			if err != nil {
				if kind, _ := release.ClassifyError(err); kind == release.ErrArtifactNotFound {
					return out, release.NewError(release.ErrUntrustedSignature, "missing external channel manifest signature")
				}
				return out, err
			}
		}
		if _, err := release.VerifyChannelManifest(st.settings.TrustedKeys, cm, cmRaw, cmDetachedSig); err != nil {
			return out, err
		}
		releases = cm.Releases
		latestVer = cm.LatestVersion
		effectiveDocURL = cmFinalURL
		effectiveBase = cmBase
	}

	return release.VerifiedIndex{
		Index:           idx,
		Channel:         ep.Channel,
		LatestVersion:   latestVer,
		Releases:        releases,
		EffectiveDocURL: effectiveDocURL,
		EffectiveBase:   effectiveBase,
		MatchedKeyID:    matchedID,
		RawJSON:         rawJSON,
	}, nil
}

func (c *Client) FetchText(ctx context.Context, ep release.Endpoint, effectiveDocURL, schemaBaseURL, targetURI string, maxBytes int64) (out string, opErr error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if maxBytes <= 0 || maxBytes > maxMetadataBytes {
		maxBytes = 256 << 10
	}
	st := c.activeState(ctx)
	entryURL, httpClient, err := c.prepareEndpoint(st, ep)
	if err != nil {
		return "", err
	}
	resolved, err := release.ResolveURI(effectiveDocURL, schemaBaseURL, targetURI, st.settings.AllowInsecureHTTP)
	if err != nil {
		return "", err
	}

	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		return "", classifyGateErr(err)
	}
	defer func() {
		finish(isUpstreamFailure(opErr, parent))
	}()

	data, _, err := c.fetchBoundedBytes(ctx, httpClient, ep, entryURL, resolved, maxBytes)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (c *Client) DownloadResource(
	ctx context.Context,
	ep release.Endpoint,
	effectiveDocURL, schemaBaseURL string,
	res release.ResourceSpec,
	dst io.Writer,
	onProgress release.TransferProgressFunc,
) (usedURL string, opErr error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	st := c.activeState(ctx)
	wantSHA, ok := res.SHA256Hex()
	if !ok || res.Size <= 0 || res.Size > st.settings.MaxBundleBytes {
		return "", release.NewError(release.ErrInvalidContract, "resource exceeds byte ceiling or carries invalid digest")
	}
	entryURL, httpClient, err := c.prepareEndpoint(st, ep)
	if err != nil {
		return "", err
	}
	candidates, err := release.ResolveCandidateURIs(effectiveDocURL, schemaBaseURL, res.URL, res.URLs, st.settings.AllowInsecureHTTP)
	if err != nil {
		return "", err
	}

	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		return "", classifyGateErr(err)
	}
	defer func() {
		finish(isUpstreamFailure(opErr, parent))
	}()

	attemptsPerURL := st.settings.PerURLRetryAttempts
	if attemptsPerURL < 1 {
		attemptsPerURL = 1
	}

	var lastErr error
	resetDst, canReset := dst.(resettableWriter)

	for _, candidateURL := range candidates {
		for attempt := 0; attempt < attemptsPerURL; attempt++ {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			written, attemptErr := c.streamSingleURL(ctx, httpClient, ep, entryURL, candidateURL, res.Size, wantSHA, dst, onProgress)
			if attemptErr == nil {
				return candidateURL, nil
			}
			lastErr = attemptErr
			// Security or contract mismatches (SSRF block, digest mismatch, size mismatch) fail fast on this URL.
			if kind, classified := release.ClassifyError(attemptErr); classified && kind == release.ErrBlockedAddress {
				break
			}
			if written > 0 {
				if !canReset {
					return "", attemptErr
				}
				if _, seekErr := resetDst.Seek(0, io.SeekStart); seekErr != nil {
					return "", attemptErr
				}
				if truncErr := resetDst.Truncate(0); truncErr != nil {
					return "", attemptErr
				}
			}
			if kind, classified := release.ClassifyError(attemptErr); classified && (kind == release.ErrInvalidContract || kind == release.ErrArtifactNotFound) {
				break
			}
		}
	}
	if lastErr != nil {
		return "", lastErr
	}
	return "", release.NewError(release.ErrUpstreamUnavailable, "all candidate download URLs failed")
}

func (c *Client) streamSingleURL(
	ctx context.Context,
	hc *http.Client,
	ep release.Endpoint,
	entryOriginURL string,
	targetURL string,
	expectedBytes int64,
	expectedSHA256 string,
	dst io.Writer,
	onProgress release.TransferProgressFunc,
) (int64, error) {
	req, err := newGETRequest(ctx, ep, entryOriginURL, targetURL)
	if err != nil {
		return 0, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := checkStatus(resp.StatusCode); err != nil {
		return 0, err
	}

	hasher := sha256.New()
	pw := &progressTapWriter{
		dst:        io.MultiWriter(dst, hasher),
		total:      expectedBytes,
		activeURL:  targetURL,
		onProgress: onProgress,
		clock:      c.now,
	}
	limited := io.LimitReader(resp.Body, expectedBytes+1)
	written, copyErr := io.Copy(pw, limited)
	if copyErr != nil {
		return written, mapTransportError(copyErr)
	}
	if written != expectedBytes {
		return written, release.NewError(release.ErrInvalidContract, "downloaded resource byte length mismatch")
	}
	if hex.EncodeToString(hasher.Sum(nil)) != expectedSHA256 {
		return written, release.NewError(release.ErrInvalidContract, "downloaded resource SHA-256 mismatch")
	}
	if onProgress != nil {
		onProgress(written, expectedBytes, targetURL)
	}
	return written, nil
}

type progressTapWriter struct {
	dst          io.Writer
	total        int64
	written      int64
	lastReported int64
	lastTick     time.Time
	activeURL    string
	onProgress   release.TransferProgressFunc
	clock        func() time.Time
}

func (p *progressTapWriter) Write(buf []byte) (int, error) {
	n, err := p.dst.Write(buf)
	if n > 0 {
		p.written += int64(n)
		if p.onProgress != nil {
			now := p.clock()
			if p.lastTick.IsZero() || p.written-p.lastReported >= 64<<10 || now.Sub(p.lastTick) >= 120*time.Millisecond {
				p.lastReported = p.written
				p.lastTick = now
				p.onProgress(p.written, p.total, p.activeURL)
			}
		}
	}
	return n, err
}

func (c *Client) prepareEndpoint(st *compiledState, ep release.Endpoint) (string, *http.Client, error) {
	if st.http == nil {
		return "", nil, release.NewError(release.ErrUpstreamUnavailable, "outbound HTTP client not configured")
	}
	entryRaw := strings.TrimSpace(ep.URL)
	if entryRaw == "" {
		entryRaw = st.settings.DefaultFeedURL
	}
	parsed, err := release.ValidateEntryURL(entryRaw, st.settings.AllowInsecureHTTP)
	if err != nil {
		return "", nil, err
	}
	if ep.Auth == release.AuthBearer && strings.TrimSpace(ep.BearerToken) == "" {
		return "", nil, release.NewError(release.ErrInvalidEndpoint, "bearer auth selected without token")
	}
	return parsed.String(), st.http, nil
}

func (c *Client) fetchBoundedBytes(ctx context.Context, hc *http.Client, ep release.Endpoint, entryOriginURL, targetURL string, maxBytes int64) ([]byte, string, error) {
	req, err := newGETRequest(ctx, ep, entryOriginURL, targetURL)
	if err != nil {
		return nil, "", err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := checkStatus(resp.StatusCode); err != nil {
		return nil, "", err
	}
	finalURL := targetURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", mapTransportError(err)
	}
	if int64(len(data)) > maxBytes {
		return nil, "", release.NewError(release.ErrInvalidContract, "upstream payload exceeded byte limit")
	}
	return data, finalURL, nil
}

func newGETRequest(ctx context.Context, ep release.Endpoint, entryOriginURL, targetURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, release.NewError(release.ErrInvalidEndpoint, "invalid request URL")
	}
	req.Header.Set("Accept", "application/json, application/octet-stream, text/plain")
	// Attach private feed credentials strictly when targeting the configured feed's own origin.
	if ep.Auth == release.AuthBearer && ep.BearerToken != "" && release.SameOrigin(entryOriginURL, targetURL) {
		req.Header.Set("Authorization", "Bearer "+ep.BearerToken)
	}
	return req, nil
}

func checkStatus(code int) error {
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusNotFound:
		return release.NewError(release.ErrArtifactNotFound, "feed artifact returned 404")
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return release.NewError(release.ErrInvalidEndpoint, "feed rejected authentication")
	default:
		return release.NewError(release.ErrUpstreamUnavailable, "feed returned unexpected HTTP status")
	}
}

func mapTransportError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if _, ok := release.ClassifyError(err); ok {
		return err
	}
	if errors.Is(err, transport.ErrHTTPCertificate) {
		return release.NewError(release.ErrInvalidEndpoint, "TLS certificate verification failed")
	}
	return release.NewError(release.ErrUpstreamUnavailable, "outbound feed request failed")
}

func classifyGateErr(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return release.NewError(release.ErrUpstreamUnavailable, "release feed circuit or concurrency gate rejected call")
}

func isUpstreamFailure(err error, parent context.Context) bool {
	if err == nil || parent.Err() != nil || errors.Is(err, context.Canceled) {
		return false
	}
	if kind, ok := release.ClassifyError(err); ok {
		return kind == release.ErrUpstreamUnavailable
	}
	return true
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

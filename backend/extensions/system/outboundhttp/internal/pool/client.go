package pool

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func Register(out spi.UnitSink, transport http.RoundTripper) (*http.Client, error) {
	return RegisterWithSettings(out, transport, defaults())
}

func RegisterWithSettings(out spi.UnitSink, transport http.RoundTripper, settings Settings) (*http.Client, error) {
	if settings == (Settings{}) {
		settings = defaults()
	}
	fallbackTimeout := settings.FallbackTimeout
	if fallbackTimeout <= 0 {
		fallbackTimeout = DefaultFallbackTimeout
	}

	var owned *http.Transport
	if base, ok := transport.(*http.Transport); ok {
		owned = base.Clone()
		owned.MaxIdleConns = settings.Idle
		owned.MaxIdleConnsPerHost = settings.IdlePerHost
		owned.MaxConnsPerHost = settings.ConnectionsPerHost
		owned.DialContext = (&net.Dialer{Timeout: settings.Dial, KeepAlive: 30 * time.Second}).DialContext
		owned.ResponseHeaderTimeout = settings.ResponseHeader
		transport = &fallbackDeadlineTransport{next: owned, fallback: fallbackTimeout}
	}
	unit := host.Unit{ID: "system.outboundhttp.client"}
	if owned != nil {
		unit.Init = func(_ context.Context, resources host.ResourceScope, _ host.TaskScope) error {
			return resources.Defer("idle HTTP connections", func(context.Context) error { owned.CloseIdleConnections(); return nil })
		}
	}
	if err := out.Add(unit); err != nil {
		return nil, err
	}
	return &http.Client{Transport: transport}, nil
}

// fallbackDeadlineTransport enforces a sane fallback request+body deadline (e.g. 60s)
// whenever the caller's context carries no deadline, preventing trickling response
// bodies from leaking goroutines and connections forever without truncating explicit
// longer caller deadlines.
type fallbackDeadlineTransport struct {
	next     http.RoundTripper
	fallback time.Duration
}

func (t *fallbackDeadlineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.fallback <= 0 || req == nil {
		return t.next.RoundTrip(req)
	}
	if _, hasDeadline := req.Context().Deadline(); hasDeadline {
		return t.next.RoundTrip(req)
	}
	ctx, cancel := context.WithTimeout(req.Context(), t.fallback)
	resp, err := t.next.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel()
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		cancel()
		return resp, nil
	}
	resp.Body = &cancelOnCloseBody{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

func (t *fallbackDeadlineTransport) CloseIdleConnections() {
	if closer, ok := t.next.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func (t *fallbackDeadlineTransport) WithHTTPTransport(mapFn func(*http.Transport) *http.Transport) (http.RoundTripper, bool) {
	if ht, ok := t.next.(*http.Transport); ok {
		return &fallbackDeadlineTransport{next: mapFn(ht), fallback: t.fallback}, true
	}
	if nested, ok := t.next.(interface {
		WithHTTPTransport(func(*http.Transport) *http.Transport) (http.RoundTripper, bool)
	}); ok {
		if mapped, changed := nested.WithHTTPTransport(mapFn); changed {
			return &fallbackDeadlineTransport{next: mapped, fallback: t.fallback}, true
		}
	}
	return t, false
}

type cancelOnCloseBody struct {
	io.ReadCloser
	once   sync.Once
	cancel context.CancelFunc
}

func (b *cancelOnCloseBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.once.Do(b.cancel)
	}
	return n, err
}

func (b *cancelOnCloseBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.cancel)
	return err
}

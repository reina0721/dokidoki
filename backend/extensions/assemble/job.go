package assemble

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const healthcheckProbeTimeout = 3 * time.Second

// RunOnce executes all selected Start steps, including any one-shot work, and drains.
func RunOnce(ctx context.Context, catalog Catalog, diagnostics io.Writer) error {
	return runJob(ctx, catalog, diagnostics, false)
}

// Supervise waits for a process signal or critical task failure before draining.
func Supervise(ctx context.Context, catalog Catalog, diagnostics io.Writer) error {
	return runJob(ctx, catalog, diagnostics, true)
}

func runJob(ctx context.Context, catalog Catalog, diagnostics io.Writer, supervised bool) (err error) {
	phase := "assemble"
	defer func() {
		if err == nil || diagnostics == nil {
			return
		}
		fields := []slog.Attr{slog.String("profile", catalog.Profile.ID), slog.String("phase", phase)}
		if ids := MissingSelectedUnits(err); len(ids) > 0 {
			fields = append(fields, slog.Any("missing_units", ids))
		}
		if owner, field, ok := ConfigurationLocation(err); ok {
			fields = append(fields, slog.String("owner", owner))
			if field != "" {
				fields = append(fields, slog.String("field", field))
			}
		}
		if detail := SanitizeError(err); detail != "" {
			fields = append(fields, slog.String("error", detail))
		}
		slog.New(slog.NewJSONHandler(diagnostics, nil)).LogAttrs(context.Background(), slog.LevelError, "maintenance failed", fields...)
	}()
	plan, err := Build(ctx, catalog, nil)
	if err != nil {
		return err
	}
	phase = "host"
	app, err := host.New(plan, host.Options{OneShot: !supervised})
	if err != nil {
		return err
	}
	phase = "run"
	if err = app.Start(ctx); err != nil {
		return err
	}
	cause := ctx.Err()
	if supervised {
		cause = app.Wait(ctx)
	}
	if cause == nil || !supervised {
		phase = "stop"
	}
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	return errors.Join(cause, app.Stop(drain))
}

// DiagnosticSink buffers terminal command diagnostics and enriches fatal exit output
// with a credential-sanitized error field while preserving single-JSON-line output.
func (c Catalog) DiagnosticSink(dst io.Writer) (io.Writer, func(error)) {
	if dst == nil {
		return nil, func(error) {}
	}
	var buf bytes.Buffer
	flush := func(err error) {
		raw := buf.Bytes()
		if err == nil {
			if len(raw) > 0 {
				// Terminal stderr pass-through has no fallback sink if the descriptor is closed.
				_, _ = dst.Write(raw)
			}
			return
		}
		detail := SanitizeError(err)
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 {
			attrs := []slog.Attr{
				slog.String("profile", c.Profile.ID),
				slog.String("phase", "command"),
			}
			if ids := MissingSelectedUnits(err); len(ids) > 0 {
				attrs = append(attrs, slog.Any("missing_units", ids))
			}
			if owner, field, ok := ConfigurationLocation(err); ok {
				attrs = append(attrs, slog.String("owner", owner))
				if field != "" {
					attrs = append(attrs, slog.String("field", field))
				}
			}
			if detail != "" {
				attrs = append(attrs, slog.String("error", detail))
			}
			slog.New(slog.NewJSONHandler(dst, nil)).LogAttrs(context.Background(), slog.LevelError, "command failed", attrs...)
			return
		}
		if trimmed[0] == '{' {
			dec := json.NewDecoder(bytes.NewReader(trimmed))
			dec.UseNumber()
			var record map[string]any
			if decErr := dec.Decode(&record); decErr == nil && record != nil {
				var trailing any
				if dec.Decode(&trailing) == io.EOF {
					existing, _ := record["error"].(string)
					if strings.TrimSpace(existing) == "" && detail != "" {
						record["error"] = detail
					}
					if line, marshalErr := json.Marshal(record); marshalErr == nil {
						line = append(line, '\n')
						// Terminal stderr flush on fatal command exit has no secondary recovery sink.
						_, _ = dst.Write(line)
						return
					}
				}
			}
		}
		// Preserve human CLI usage text and append sanitized failure detail when absent.
		_, _ = dst.Write(raw)
		if detail != "" && !strings.Contains(string(raw), detail) {
			if !bytes.HasSuffix(raw, []byte("\n")) {
				// Terminal stderr newline separator before fatal exit.
				_, _ = dst.Write([]byte("\n"))
			}
			// Terminal stderr summary line on CLI argument or file failure.
			_, _ = io.WriteString(dst, "error: "+detail+"\n")
		}
	}
	return &buf, flush
}

// IsHealthcheckArgs reports whether CLI arguments request a local container health probe.
func (c Catalog) IsHealthcheckArgs(args []string) bool {
	if len(args) == 0 {
		return false
	}
	requested := false
	for _, arg := range args {
		if strings.HasPrefix(arg, "-test.") {
			return false
		}
		switch arg {
		case "-healthcheck", "--healthcheck":
			requested = true
		default:
			return false
		}
	}
	return requested
}

// ProbeLocalHealth probes the local loopback /healthz endpoint configured for this
// delivery profile so distroless containers can execute native Docker HEALTHCHECKs.
func (c Catalog) ProbeLocalHealth(ctx context.Context) error {
	cat := c
	if cat.NewBindings != nil {
		cat.Bindings = maps.Clone(cat.Bindings)
		cat.Loaders = maps.Clone(cat.Loaders)
		cat.SectionLoaders = maps.Clone(cat.SectionLoaders)
		if cat.Bindings == nil {
			cat.Bindings = map[string]Register{}
		}
		if cat.Loaders == nil {
			cat.Loaders = map[string]func(context.Context) (Register, error){}
		}
		if _, err := invoke(func() (struct{}, error) { cat.NewBindings(&cat); return struct{}{}, nil }); err != nil {
			return err
		}
	}
	var values map[string]string
	if cat.Source != nil {
		loaded, err := invoke(func() (map[string]string, error) {
			return cat.Source(ctx, []string{"SERVER_PORT", "SERVER_TLS_MODE", "REALTIME_LISTEN_PORT", "REALTIME_TLS_MODE"})
		})
		if err != nil {
			detail := SanitizeError(err)
			if detail == "" {
				return errors.New("load healthcheck configuration")
			}
			return fmt.Errorf("load healthcheck configuration: %s", detail)
		}
		values = loaded
	}
	lookup := func(key string) string {
		return strings.TrimSpace(values[key])
	}

	var port, tlsMode string
	switch {
	case slices.Contains(cat.Profile.Selected, "system.http.accept"):
		port = lookup("SERVER_PORT")
		if port == "" {
			port = "30000"
		}
		tlsMode = lookup("SERVER_TLS_MODE")
		if tlsMode == "" {
			tlsMode = "direct"
		}
	case slices.Contains(cat.Profile.Selected, "system.http.stream"):
		port = lookup("REALTIME_LISTEN_PORT")
		if port == "" {
			port = lookup("SERVER_PORT")
		}
		if port == "" {
			port = "30000"
		}
		tlsMode = lookup("REALTIME_TLS_MODE")
		if tlsMode == "" {
			tlsMode = lookup("SERVER_TLS_MODE")
		}
		if tlsMode == "" {
			tlsMode = "proxy"
		}
	default:
		// Listener-less deliveries (async-worker, media-worker, system-updater, ops) expose no
		// network endpoint. The container runtime already tracks PID 1 liveness, so the probe
		// only confirms the binary starts and its configuration source loads, and never boots
		// a second copy of the workload.
		return nil
	}

	parsedPort, err := strconv.ParseInt(port, 10, 32)
	if err != nil || parsedPort < 1 || parsedPort > 65535 {
		return errors.New("invalid healthcheck port")
	}
	scheme := "http"
	switch tlsMode {
	case "proxy":
		scheme = "http"
	case "direct":
		scheme = "https"
	default:
		return errors.New("invalid healthcheck TLS mode")
	}

	probeCtx, cancel := context.WithTimeout(ctx, healthcheckProbeTimeout)
	defer cancel()

	targetURL := scheme + "://127.0.0.1:" + strconv.FormatInt(parsedPort, 10) + "/healthz"
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return fmt.Errorf("build healthcheck request: %w", err)
	}

	transport := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: "localhost",
			// Loopback-only self-probe must accept the process's ephemeral direct-TLS localhost certificate.
			InsecureSkipVerify: scheme == "https",
		},
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   healthcheckProbeTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck %s failed: %s", targetURL, SanitizeError(err))
	}
	defer func() {
		// Drain small probe body before closing so loopback socket closes cleanly without RST.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		// Probe response body is read-only and DisableKeepAlives tears down the loopback socket unconditionally.
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck %s returned status %d", targetURL, resp.StatusCode)
	}
	return nil
}

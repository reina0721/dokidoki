package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const (
	maxVTTResponseBytes = 16 << 20 // 16 MiB cap on returned subtitle payload
	cliWaitDelay        = 3 * time.Second
)

// Client implements contracts/infra/asr.Transcriber across disabled, http, cli, and sandbox drivers.
type Client struct {
	settings Settings
	borrowed *http.Client
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[DynamicSettings]
	liveSnap bool

	httpMu        sync.Mutex
	boundEndpoint string
	boundHTTP     *http.Client
	boundErr      error
}

// New constructs a Client without mutating the borrowed HTTP client or executing I/O.
func New(s Settings, borrowed *http.Client, gate dependency.Gate) *Client {
	if s.Driver == "" {
		s.Driver = DriverDisabled
	}
	c := &Client{
		settings: s,
		borrowed: borrowed,
		gate:     gate,
	}
	if s.Driver == DriverHTTP && borrowed != nil && s.HTTPEndpoint != "" {
		c.boundEndpoint = s.HTTPEndpoint
		bound, err := transport.SameOriginClient(borrowed, s.HTTPEndpoint)
		if err != nil {
			c.boundErr = &configport.FieldError{Field: "ASR_HTTP_ENDPOINT"}
			return c
		}
		c.boundHTTP = bound
	}
	return c
}

func (c *Client) WithRuntimeCfg(reader runtimecfg.Reader) *Client {
	c.reader = reader
	if reader == nil {
		return c
	}
	_, c.liveSnap = reader.(runtimecfg.SnapshotProvider)
	c.snap = runtimecfg.NewSnapshot(reader, Namespace, c.settings.Dynamic())
	return c
}

func (c *Client) currentSettings(ctx context.Context) Settings {
	if c.snap != nil && c.liveSnap {
		return applyDynamic(c.settings, c.snap.Get())
	}
	if c.reader != nil {
		if loaded, _, err := runtimecfg.Load(ctx, c.reader, Namespace, c.settings.Dynamic()); err == nil {
			return applyDynamic(c.settings, loaded)
		}
	}
	return c.settings
}

func (c *Client) resolveHTTPClient(endpoint string) (*http.Client, error) {
	if c.borrowed == nil || endpoint == "" {
		return nil, nil
	}
	c.httpMu.Lock()
	defer c.httpMu.Unlock()
	if c.boundEndpoint == endpoint && (c.boundHTTP != nil || c.boundErr != nil) {
		return c.boundHTTP, c.boundErr
	}
	bound, err := transport.SameOriginClient(c.borrowed, endpoint)
	c.boundEndpoint = endpoint
	if err != nil {
		c.boundHTTP = nil
		c.boundErr = &configport.FieldError{Field: "ASR_HTTP_ENDPOINT"}
		return nil, c.boundErr
	}
	c.boundHTTP = bound
	c.boundErr = nil
	return bound, nil
}

func (c *Client) Transcribe(ctx context.Context, req asr.Request) (asr.Result, error) {
	if err := ctx.Err(); err != nil {
		return asr.Result{}, err
	}
	cfg := c.currentSettings(ctx)
	switch cfg.Driver {
	case DriverDisabled, "":
		return asr.Result{}, asr.ErrUnavailable
	case DriverSandbox:
		return c.transcribeSandbox(req)
	case DriverHTTP:
		return c.transcribeHTTP(ctx, cfg, req)
	case DriverCLI:
		return c.transcribeCLI(ctx, cfg, req)
	default:
		return asr.Result{}, asr.ErrUnavailable
	}
}

func (c *Client) transcribeSandbox(req asr.Request) (asr.Result, error) {
	lang := strings.TrimSpace(req.LanguageHint)
	if lang == "" {
		lang = "en"
	}
	raw := "WEBVTT\n\n00:00:00.000 --> 00:00:02.500\nSandbox transcription segment one.\n\n00:00:02.500 --> 00:00:05.000\nSandbox transcription segment two.\n"
	normalized, cues, err := ParseWebVTT(raw)
	if err != nil {
		return asr.Result{}, err
	}
	return asr.Result{
		Language: lang,
		WebVTT:   normalized,
		Cues:     cues,
	}, nil
}

func (c *Client) transcribeHTTP(ctx context.Context, cfg Settings, req asr.Request) (out asr.Result, opErr error) {
	httpClient, cfgErr := c.resolveHTTPClient(cfg.HTTPEndpoint)
	if cfgErr != nil {
		return out, cfgErr
	}
	if cfg.HTTPEndpoint == "" || httpClient == nil {
		return out, asr.ErrUnavailable
	}
	if strings.TrimSpace(req.AudioPath) == "" {
		return out, fmt.Errorf("audio path is required")
	}

	audioFile, err := os.Open(req.AudioPath)
	if err != nil {
		return out, fmt.Errorf("open audio input: %w", err)
	}
	closeAudioOnce := sync.OnceFunc(func() {
		// Read-only local audio descriptor closed on early exit or once pipe streaming finishes.
		_ = audioFile.Close()
	})

	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		closeAudioOnce()
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return out, err
		}
		return out, fmt.Errorf("%w: %v", asr.ErrUnavailable, err)
	}
	defer func() {
		finish(opErr != nil && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	contentType := mw.FormDataContentType()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.HTTPEndpoint, pr)
	if err != nil {
		closeAudioOnce()
		_ = pr.Close() // Release unused pipe reader before returning request construction error.
		_ = pw.Close() // Release unused pipe writer before returning request construction error.
		return out, fmt.Errorf("%w: %v", asr.ErrUnavailable, err)
	}
	httpReq.Header.Set("Content-Type", contentType)
	httpReq.Header.Set("Accept", "text/vtt, text/plain")
	if cfg.HTTPAPIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+cfg.HTTPAPIKey)
	}

	streamDone := make(chan struct{})
	go func() {
		defer close(streamDone)
		defer closeAudioOnce()
		writeErr := writeMultipartStream(mw, audioFile, filepath.Base(req.AudioPath), cfg, req.LanguageHint)
		// Propagate nil (EOF) or exact read/multipart error to the HTTP client request reader.
		_ = pw.CloseWithError(writeErr)
	}()
	defer func() {
		// Closing pr unblocks any pending pw.Write immediately on early upstream rejection or context cancel.
		_ = pr.Close()
		<-streamDone
	}()

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return out, transport.HTTPFailure(err, asr.ErrUnavailable)
	}
	defer func() {
		_ = resp.Body.Close() // Upstream HTTP response body close follows complete read or error exit.
	}()

	payload, readErr := io.ReadAll(io.LimitReader(resp.Body, maxVTTResponseBytes+1))
	if readErr != nil {
		return out, transport.HTTPFailure(readErr, asr.ErrUnavailable)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("%w: upstream returned HTTP %d", asr.ErrUnavailable, resp.StatusCode)
	}
	if int64(len(payload)) > maxVTTResponseBytes {
		return out, fmt.Errorf("%w: WebVTT response exceeded limit", asr.ErrUnavailable)
	}

	normalized, cues, err := ParseWebVTT(string(payload))
	if err != nil {
		return out, fmt.Errorf("%w: %v", asr.ErrUnavailable, err)
	}

	return asr.Result{
		Language: strings.TrimSpace(req.LanguageHint),
		WebVTT:   normalized,
		Cues:     cues,
	}, nil
}

func writeMultipartStream(writer *multipart.Writer, audioFile io.Reader, filename string, cfg Settings, languageHint string) error {
	model := cfg.Model
	if model == "" {
		model = DefaultHTTPModel
	}
	if err := writer.WriteField("model", model); err != nil {
		return fmt.Errorf("write model field: %w", err)
	}
	if err := writer.WriteField("response_format", "vtt"); err != nil {
		return fmt.Errorf("write response_format field: %w", err)
	}
	if lang := strings.TrimSpace(languageHint); lang != "" {
		if err := writer.WriteField("language", lang); err != nil {
			return fmt.Errorf("write language field: %w", err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return fmt.Errorf("create multipart file field: %w", err)
	}
	if _, err := io.Copy(part, audioFile); err != nil {
		return fmt.Errorf("stream audio into multipart body: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finalize multipart payload: %w", err)
	}
	return nil
}

func (c *Client) transcribeCLI(ctx context.Context, cfg Settings, req asr.Request) (out asr.Result, opErr error) {
	if cfg.CLIBin == "" {
		return out, asr.ErrUnavailable
	}
	if strings.TrimSpace(req.AudioPath) == "" {
		return out, fmt.Errorf("audio path is required")
	}

	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return out, err
		}
		return out, fmt.Errorf("%w: %v", asr.ErrUnavailable, err)
	}
	defer func() {
		finish(opErr != nil && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	outDir, err := os.MkdirTemp("", "dokidoki-asr-*")
	if err != nil {
		return out, fmt.Errorf("create temporary ASR output directory: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(outDir) // Temporary CLI output directory holds no persisted state after reading VTT.
	}()

	args := []string{
		req.AudioPath,
		"--output_format", "vtt",
		"--output_dir", outDir,
	}
	if cfg.CLIModelPath != "" {
		args = append(args, "--model", cfg.CLIModelPath)
	}
	if lang := strings.TrimSpace(req.LanguageHint); lang != "" {
		args = append(args, "--language", lang)
	}

	cmd := exec.CommandContext(ctx, cfg.CLIBin, args...)
	configureProcessGroup(cmd)
	cmd.WaitDelay = cliWaitDelay

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return out, ctxErr
		}
		if errors.Is(err, exec.ErrNotFound) {
			return out, fmt.Errorf("%w: cli binary %q not found", asr.ErrUnavailable, cfg.CLIBin)
		}
		return out, fmt.Errorf("%w: cli failed: %v (%s)", asr.ErrUnavailable, err, strings.TrimSpace(stderr.String()))
	}

	vttPath, err := findGeneratedVTT(outDir, req.AudioPath)
	if err != nil {
		return out, fmt.Errorf("%w: %v", asr.ErrUnavailable, err)
	}

	rawVTT, err := os.ReadFile(vttPath)
	if err != nil {
		return out, fmt.Errorf("read generated VTT: %w", err)
	}
	normalized, cues, err := ParseWebVTT(string(rawVTT))
	if err != nil {
		return out, fmt.Errorf("%w: %v", asr.ErrUnavailable, err)
	}

	return asr.Result{
		Language: strings.TrimSpace(req.LanguageHint),
		WebVTT:   normalized,
		Cues:     cues,
	}, nil
}

func findGeneratedVTT(outDir, audioPath string) (string, error) {
	base := filepath.Base(audioPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	preferred := filepath.Join(outDir, stem+".vtt")
	if st, err := os.Stat(preferred); err == nil && !st.IsDir() {
		return preferred, nil
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		return "", err
	}
	var candidates []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".vtt") {
			candidates = append(candidates, filepath.Join(outDir, entry.Name()))
		}
	}
	slices.Sort(candidates)
	if len(candidates) == 0 {
		return "", fmt.Errorf("no .vtt output found in %s", outDir)
	}
	return candidates[0], nil
}

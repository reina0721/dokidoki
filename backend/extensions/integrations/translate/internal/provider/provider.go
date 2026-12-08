package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/translate"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const maxResponseBytes = 256 << 10

var (
	ErrInvalidRequest = errors.New("translate request requires target language")
	ErrUnavailable    = errors.New("translation provider is unavailable")
)

type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type Adapter struct {
	settings Settings
	http     HTTPDoer
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[DynamicSettings]
	liveSnap bool
}

func New(s Settings, client HTTPDoer, gate dependency.Gate) *Adapter {
	return &Adapter{
		settings: s,
		http:     client,
		gate:     gate,
	}
}

func (a *Adapter) WithRuntimeCfg(reader runtimecfg.Reader) *Adapter {
	a.reader = reader
	if reader == nil {
		return a
	}
	_, a.liveSnap = reader.(runtimecfg.SnapshotProvider)
	a.snap = runtimecfg.NewSnapshot(reader, Namespace, a.settings.Dynamic())
	return a
}

func (a *Adapter) currentSettings(ctx context.Context) Settings {
	if a.snap != nil && a.liveSnap {
		return applyDynamic(a.settings, a.snap.Get())
	}
	if a.reader != nil {
		if loaded, _, err := runtimecfg.Load(ctx, a.reader, Namespace, a.settings.Dynamic()); err == nil {
			return applyDynamic(a.settings, loaded)
		}
	}
	return a.settings
}

func (a *Adapter) Translate(ctx context.Context, req translate.Request) (translate.Result, error) {
	if err := ctx.Err(); err != nil {
		return translate.Result{}, err
	}

	target := strings.TrimSpace(req.TargetLang)
	if target == "" {
		return translate.Result{}, ErrInvalidRequest
	}
	cfg := a.currentSettings(ctx)
	source := strings.TrimSpace(req.SourceLang)
	if strings.TrimSpace(req.Text) == "" {
		detected := source
		if detected == "" {
			detected = target
		}
		return translate.Result{
			TranslatedText:     req.Text,
			DetectedSourceLang: detected,
			Provider:           cfg.Driver,
		}, nil
	}

	switch cfg.Driver {
	case DriverSandbox, "":
		return a.translateSandbox(req.Text, source, target), nil
	case DriverLibreTranslate:
		return a.translateLibre(ctx, cfg, req.Text, source, target)
	case DriverOpenAICompat:
		return a.translateOpenAICompat(ctx, cfg, req.Text, source, target)
	default:
		return translate.Result{}, ErrUnavailable
	}
}

func (a *Adapter) translateSandbox(text, source, target string) translate.Result {
	detected := source
	if detected == "" {
		detected = detectHeuristicLang(text)
	}
	return translate.Result{
		TranslatedText:     fmt.Sprintf("[%s] %s", target, text),
		DetectedSourceLang: detected,
		Provider:           DriverSandbox,
	}
}

func (a *Adapter) translateLibre(ctx context.Context, cfg Settings, text, source, target string) (result translate.Result, operationErr error) {
	if a.http == nil || cfg.Endpoint == "" {
		return translate.Result{}, ErrUnavailable
	}

	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, a.gate)
	if err != nil {
		return translate.Result{}, err
	}
	upstreamFailure := false
	defer func() {
		finish(upstreamFailure && parent.Err() == nil && !errors.Is(operationErr, context.Canceled))
	}()

	reqCtx, cancel := context.WithTimeout(gatedCtx, effectiveTimeout(cfg))
	defer cancel()

	src := source
	if src == "" {
		src = "auto"
	}
	payload, err := json.Marshal(struct {
		Q      string `json:"q"`
		Source string `json:"source"`
		Target string `json:"target"`
		Format string `json:"format"`
		APIKey string `json:"api_key,omitempty"`
	}{
		Q:      text,
		Source: src,
		Target: target,
		Format: "text",
		APIKey: cfg.APIKey,
	})
	if err != nil {
		return translate.Result{}, ErrUnavailable
	}

	endpoint := resolveLibreEndpoint(cfg.Endpoint)
	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return translate.Result{}, ErrUnavailable
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := a.http.Do(httpReq)
	if err != nil {
		mapped := transport.HTTPFailure(err, ErrUnavailable)
		upstreamFailure = !errors.Is(mapped, context.Canceled)
		return translate.Result{}, mapped
	}
	defer func() {
		_ = resp.Body.Close() // Response body is closed after bounded translation JSON decoding.
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		upstreamFailure = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		return translate.Result{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}

	var decoded struct {
		TranslatedText   string `json:"translatedText"`
		DetectedLanguage *struct {
			Language string `json:"language"`
		} `json:"detectedLanguage"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&decoded); err != nil {
		upstreamFailure = true
		return translate.Result{}, fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}

	detected := source
	if decoded.DetectedLanguage != nil && strings.TrimSpace(decoded.DetectedLanguage.Language) != "" {
		detected = strings.TrimSpace(decoded.DetectedLanguage.Language)
	}
	return translate.Result{
		TranslatedText:     decoded.TranslatedText,
		DetectedSourceLang: detected,
		Provider:           DriverLibreTranslate,
	}, nil
}

func (a *Adapter) translateOpenAICompat(ctx context.Context, cfg Settings, text, source, target string) (result translate.Result, operationErr error) {
	if a.http == nil || cfg.Endpoint == "" {
		return translate.Result{}, ErrUnavailable
	}

	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, a.gate)
	if err != nil {
		return translate.Result{}, err
	}
	upstreamFailure := false
	defer func() {
		finish(upstreamFailure && parent.Err() == nil && !errors.Is(operationErr, context.Canceled))
	}()

	reqCtx, cancel := context.WithTimeout(gatedCtx, effectiveTimeout(cfg))
	defer cancel()

	model := cfg.Model
	if model == "" {
		model = defaultOpenAIModel
	}
	systemPrompt := fmt.Sprintf("Translate the user text into %s. Return only the translated text with no commentary.", target)
	if source != "" {
		systemPrompt = fmt.Sprintf("Translate the user text from %s into %s. Return only the translated text with no commentary.", source, target)
	}

	type chatMessage struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	payload, err := json.Marshal(struct {
		Model       string        `json:"model"`
		Temperature float64       `json:"temperature"`
		Messages    []chatMessage `json:"messages"`
	}{
		Model:       model,
		Temperature: 0,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: text},
		},
	})
	if err != nil {
		return translate.Result{}, ErrUnavailable
	}

	endpoint := resolveOpenAIEndpoint(cfg.Endpoint)
	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return translate.Result{}, ErrUnavailable
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	resp, err := a.http.Do(httpReq)
	if err != nil {
		mapped := transport.HTTPFailure(err, ErrUnavailable)
		upstreamFailure = !errors.Is(mapped, context.Canceled)
		return translate.Result{}, mapped
	}
	defer func() {
		_ = resp.Body.Close() // Response body is closed after bounded chat-completion JSON decoding.
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		upstreamFailure = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		return translate.Result{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}

	var decoded struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&decoded); err != nil {
		upstreamFailure = true
		return translate.Result{}, fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}
	if len(decoded.Choices) == 0 {
		upstreamFailure = true
		return translate.Result{}, fmt.Errorf("%w: empty completion choices", ErrUnavailable)
	}

	detected := source
	if detected == "" {
		detected = detectHeuristicLang(text)
	}
	return translate.Result{
		TranslatedText:     strings.TrimSpace(decoded.Choices[0].Message.Content),
		DetectedSourceLang: detected,
		Provider:           DriverOpenAICompat,
	}, nil
}

func effectiveTimeout(cfg Settings) time.Duration {
	if cfg.Timeout > 0 {
		return cfg.Timeout
	}
	return time.Duration(defaultTimeoutSeconds) * time.Second
}

func resolveLibreEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/translate"
		return u.String()
	}
	return raw
}

func resolveOpenAIEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	trimmed := strings.TrimRight(u.Path, "/")
	switch trimmed {
	case "":
		u.Path = "/v1/chat/completions"
		return u.String()
	case "/v1":
		u.Path = "/v1/chat/completions"
		return u.String()
	default:
		return raw
	}
}

func detectHeuristicLang(text string) string {
	for _, r := range text {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
			return "ja"
		}
		if unicode.Is(unicode.Hangul, r) {
			return "ko"
		}
		if unicode.Is(unicode.Han, r) {
			return "zh"
		}
	}
	return "en"
}

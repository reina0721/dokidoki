package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const maxResponseBytes = 64 << 10

type Adapter struct {
	settings Settings
	borrowed *http.Client
	clock    clock.Source
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[DynamicSettings]
	liveSnap bool

	httpMu        sync.Mutex
	boundEndpoint string
	boundHTTP     *http.Client
	boundErr      error
}

func New(s Settings, borrowed *http.Client, clk clock.Source, gate dependency.Gate) *Adapter {
	adapter := &Adapter{
		settings: s,
		borrowed: borrowed,
		clock:    clk,
		gate:     gate,
	}
	if s.Mode != ModeHTTP || borrowed == nil || s.Endpoint == "" {
		return adapter
	}
	adapter.boundEndpoint = s.Endpoint
	bound, err := transport.SameOriginClient(borrowed, s.Endpoint)
	if err != nil {
		adapter.boundErr = &configport.FieldError{Field: "REALNAME_PROVIDER_ENDPOINT"}
		return adapter
	}
	adapter.boundHTTP = bound
	return adapter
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

func (a *Adapter) resolveHTTPClient(endpoint string) (*http.Client, error) {
	if a.borrowed == nil || endpoint == "" {
		return nil, nil
	}
	a.httpMu.Lock()
	defer a.httpMu.Unlock()
	if a.boundEndpoint == endpoint && (a.boundHTTP != nil || a.boundErr != nil) {
		return a.boundHTTP, a.boundErr
	}
	bound, err := transport.SameOriginClient(a.borrowed, endpoint)
	a.boundEndpoint = endpoint
	if err != nil {
		a.boundHTTP = nil
		a.boundErr = &configport.FieldError{Field: "REALNAME_PROVIDER_ENDPOINT"}
		return nil, a.boundErr
	}
	a.boundHTTP = bound
	a.boundErr = nil
	return bound, nil
}

func (a *Adapter) Verify(ctx context.Context, req realname.Request) (realname.Result, error) {
	if err := ctx.Err(); err != nil {
		return realname.Result{}, err
	}

	cfg := a.currentSettings(ctx)
	switch cfg.Mode {
	case ModeDisabled, "":
		return realname.Result{}, realname.ErrUnavailable
	case ModeSandbox:
		return a.verifySandbox(req)
	case ModeHTTP:
		return a.verifyHTTP(ctx, cfg, req)
	default:
		return realname.Result{}, realname.ErrUnavailable
	}
}

func (a *Adapter) verifySandbox(req realname.Request) (realname.Result, error) {
	name, docType, docNum, ok := sanitizeRequest(req)
	if !ok {
		return realname.Result{}, realname.ErrInvalidDocument
	}

	now := clock.Now(a.clock)
	ref := sandboxRef(docType, docNum)
	maskedName := MaskName(name)
	maskedDoc := MaskDocument(docNum)

	switch docType {
	case "national_id":
		ym, adult, valid := parsePRCNationalID(docNum, now)
		if !valid {
			return realname.Result{}, realname.ErrInvalidDocument
		}
		return realname.Result{
			Verified:       true,
			Adult:          adult,
			BirthYearMonth: ym,
			ProviderRef:    ref,
			MaskedName:     maskedName,
			MaskedDocument: maskedDoc,
		}, nil
	case "passport":
		if !validPassportNumber(docNum) {
			return realname.Result{}, realname.ErrInvalidDocument
		}
		return realname.Result{
			Verified:       true,
			Adult:          true,
			ProviderRef:    ref,
			MaskedName:     maskedName,
			MaskedDocument: maskedDoc,
		}, nil
	default:
		return realname.Result{}, realname.ErrInvalidDocument
	}
}

func (a *Adapter) verifyHTTP(ctx context.Context, cfg Settings, req realname.Request) (result realname.Result, operationErr error) {
	httpClient, cfgErr := a.resolveHTTPClient(cfg.Endpoint)
	if cfgErr != nil || httpClient == nil || cfg.Endpoint == "" {
		return realname.Result{}, realname.ErrUnavailable
	}
	name, docType, docNum, ok := sanitizeRequest(req)
	if !ok {
		return realname.Result{}, realname.ErrInvalidDocument
	}

	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, a.gate)
	if err != nil {
		return realname.Result{}, err
	}
	upstreamFailure := false
	defer func() {
		finish(upstreamFailure && parent.Err() == nil && !errors.Is(operationErr, context.Canceled))
	}()

	body, err := json.Marshal(struct {
		FullName       string `json:"fullName"`
		DocumentType   string `json:"documentType"`
		DocumentNumber string `json:"documentNumber"`
	}{
		FullName:       name,
		DocumentType:   docType,
		DocumentNumber: docNum,
	})
	if err != nil {
		return realname.Result{}, realname.ErrInvalidDocument
	}

	httpReq, err := http.NewRequestWithContext(gatedCtx, http.MethodPost, cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return realname.Result{}, realname.ErrUnavailable
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		mapped := transport.HTTPFailure(err, realname.ErrUnavailable)
		upstreamFailure = !errors.Is(mapped, context.Canceled)
		return realname.Result{}, mapped
	}
	defer func() {
		_ = resp.Body.Close() // Response body is closed after bounded verification payload decoding.
	}()

	switch resp.StatusCode {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return realname.Result{}, realname.ErrInvalidDocument
	case http.StatusForbidden, http.StatusConflict:
		return realname.Result{}, realname.ErrRejected
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		upstreamFailure = true
		return realname.Result{}, realname.ErrUnavailable
	}

	var payload struct {
		Verified       bool   `json:"verified"`
		Adult          bool   `json:"adult"`
		BirthYearMonth string `json:"birthYearMonth"`
		ProviderRef    string `json:"providerRef"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&payload); err != nil {
		upstreamFailure = true
		return realname.Result{}, realname.ErrUnavailable
	}
	ym := strings.TrimSpace(payload.BirthYearMonth)
	if ym != "" && !validBirthYearMonth(ym) {
		upstreamFailure = true
		return realname.Result{}, realname.ErrUnavailable
	}

	res := realname.Result{
		Verified:       payload.Verified,
		Adult:          payload.Verified && payload.Adult,
		BirthYearMonth: ym,
		ProviderRef:    strings.TrimSpace(payload.ProviderRef),
		MaskedName:     MaskName(name),
		MaskedDocument: MaskDocument(docNum),
	}
	if !payload.Verified {
		return res, realname.ErrRejected
	}
	return res, nil
}

func sanitizeRequest(req realname.Request) (name, docType, docNum string, ok bool) {
	name = strings.TrimSpace(req.FullName)
	docType = strings.ToLower(strings.TrimSpace(req.DocumentType))
	docNum = strings.ToUpper(strings.TrimSpace(req.DocumentNumber))

	nameRunes := []rune(name)
	if len(nameRunes) < 2 || len(nameRunes) > 64 || docType == "" || docNum == "" || len(docNum) > 64 {
		return "", "", "", false
	}
	for _, r := range nameRunes {
		if unicode.IsControl(r) {
			return "", "", "", false
		}
	}
	for _, r := range docNum {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", "", "", false
		}
	}
	return name, docType, docNum, true
}

func sandboxRef(docType, docNum string) string {
	sum := sha256.Sum256([]byte(docType + ":" + docNum))
	return "sandbox:" + hex.EncodeToString(sum[:8])
}

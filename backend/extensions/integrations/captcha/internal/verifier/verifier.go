package verifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const maxResponseBytes = 64 << 10

var ErrUnavailable = errors.New("captcha verification provider is unavailable")

type Adapter struct {
	settings Settings
	http     *http.Client
	clock    clock.Source
	gate     dependency.Gate
}

func New(s Settings, client *http.Client, clk clock.Source) *Adapter {
	return &Adapter{
		settings: s,
		http:     client,
		clock:    clk,
	}
}

func (a *Adapter) WithGate(gate dependency.Gate) *Adapter {
	a.gate = gate
	return a
}

// IssueBuiltinToken signs a builtin challenge token in "<nonce>.<expiresUnix>.<sigHex>" format.
func IssueBuiltinToken(secret, nonce string, expiresAt time.Time) string {
	payload := nonce + "." + strconv.FormatInt(expiresAt.Unix(), 10)
	sig := computeBuiltinHMAC(secret, payload)
	return payload + "." + hex.EncodeToString(sig)
}

func computeBuiltinHMAC(secret, payload string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func (a *Adapter) Verify(ctx context.Context, req captcha.VerifyRequest) (captcha.VerifyResult, error) {
	if err := ctx.Err(); err != nil {
		return captcha.VerifyResult{}, err
	}

	driver := a.settings.Driver
	if driver == "" {
		driver = DriverBuiltin
	}

	token := strings.TrimSpace(req.Token)
	if token == "" {
		return captcha.VerifyResult{
			Passed:   false,
			Provider: driver,
			Reason:   "missing_token",
		}, nil
	}

	switch driver {
	case DriverBuiltin:
		return a.verifyBuiltin(token), nil
	case DriverTurnstile, DriverHCaptcha:
		return a.verifyRemote(ctx, driver, token, req)
	default:
		return captcha.VerifyResult{}, ErrUnavailable
	}
}

func (a *Adapter) verifyBuiltin(token string) captcha.VerifyResult {
	if a.settings.Secret == "" {
		return captcha.VerifyResult{
			Passed:   true,
			Provider: DriverBuiltin,
			Score:    1.0,
		}
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return captcha.VerifyResult{
			Passed:   false,
			Provider: DriverBuiltin,
			Reason:   "malformed_token",
		}
	}

	expiresUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return captcha.VerifyResult{
			Passed:   false,
			Provider: DriverBuiltin,
			Reason:   "malformed_expiry",
		}
	}

	providedSig, err := hex.DecodeString(parts[2])
	if err != nil {
		return captcha.VerifyResult{
			Passed:   false,
			Provider: DriverBuiltin,
			Reason:   "malformed_signature",
		}
	}

	expectedSig := computeBuiltinHMAC(a.settings.Secret, parts[0]+"."+parts[1])
	if !hmac.Equal(providedSig, expectedSig) {
		return captcha.VerifyResult{
			Passed:   false,
			Provider: DriverBuiltin,
			Reason:   "invalid_signature",
		}
	}

	if clock.Now(a.clock).Unix() >= expiresUnix {
		return captcha.VerifyResult{
			Passed:   false,
			Provider: DriverBuiltin,
			Reason:   "expired",
		}
	}

	return captcha.VerifyResult{
		Passed:   true,
		Provider: DriverBuiltin,
		Score:    1.0,
	}
}

func (a *Adapter) verifyRemote(ctx context.Context, driver, token string, req captcha.VerifyRequest) (res captcha.VerifyResult, opErr error) {
	if a.http == nil || a.settings.Secret == "" || a.settings.VerifyURL == "" {
		return captcha.VerifyResult{}, ErrUnavailable
	}
	parent := ctx
	gatedCtx, finish, err := dependency.Begin(ctx, a.gate)
	if err != nil {
		return captcha.VerifyResult{}, err
	}
	defer func() {
		finish(opErr != nil && parent.Err() == nil && !errors.Is(opErr, context.Canceled))
	}()

	form := url.Values{}
	form.Set("secret", a.settings.Secret)
	form.Set("response", token)
	if peer := strings.TrimSpace(req.RemotePeer); peer != "" {
		form.Set("remoteip", peer)
	}

	httpReq, err := http.NewRequestWithContext(gatedCtx, http.MethodPost, a.settings.VerifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return captcha.VerifyResult{}, ErrUnavailable
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := a.http.Do(httpReq)
	if err != nil {
		return captcha.VerifyResult{}, transport.HTTPFailure(err, ErrUnavailable)
	}
	defer func() {
		_ = resp.Body.Close() // Verification response body is bounded-decoded before closing connection.
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return captcha.VerifyResult{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}

	var decoded struct {
		Success    bool     `json:"success"`
		Score      float64  `json:"score"`
		Action     string   `json:"action"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&decoded); err != nil {
		return captcha.VerifyResult{}, fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}

	if !decoded.Success {
		reason := strings.Join(decoded.ErrorCodes, ",")
		if reason == "" {
			reason = "verification_failed"
		}
		return captcha.VerifyResult{
			Passed:   false,
			Provider: driver,
			Score:    decoded.Score,
			Reason:   reason,
		}, nil
	}

	if expectedAction := strings.TrimSpace(req.Action); expectedAction != "" && decoded.Action != "" && decoded.Action != expectedAction {
		return captcha.VerifyResult{
			Passed:   false,
			Provider: driver,
			Score:    decoded.Score,
			Reason:   "action_mismatch",
		}, nil
	}

	score := decoded.Score
	if score == 0 {
		score = 1.0
	}
	return captcha.VerifyResult{
		Passed:   true,
		Provider: driver,
		Score:    score,
	}, nil
}

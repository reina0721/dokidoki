package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

// PostJSON sends one bounded control-plane request. The borrowed client is pinned
// to its configured origin, including through any caller-supplied redirect hook.
func PostJSON(ctx context.Context, source *http.Client, endpoint, operation, bearer string, gate dependency.Gate, in, out any, valid func() bool) (result error) {
	rejected := errors.New("control request unavailable")
	bound, err := SameOriginClient(source, endpoint)
	if err != nil {
		return rejected
	}
	target, err := url.JoinPath(endpoint, operation)
	if err != nil {
		return rejected
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, gate)
	if err != nil {
		return err
	}
	sent := false
	defer func() { finish(sent && result != nil && parent.Err() == nil && !errors.Is(result, context.Canceled)) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return rejected
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	sent = true
	resp, err := bound.Do(req)
	if err != nil {
		return HTTPFailure(err, rejected)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return rejected
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return HTTPFailure(err, rejected)
	}
	if len(raw) > limit || json.Unmarshal(raw, out) != nil || !valid() {
		return rejected
	}
	return nil
}

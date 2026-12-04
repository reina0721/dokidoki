package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	search "github.com/reina0721/dokidoki/backend/contracts/infra/videosearch"
)

type client struct {
	roots []string
	auth  credential
	http  *http.Client
	gate  dependency.Gate
}
type reader struct{ *client }
type writer struct{ *client }

func New(s Settings, h *http.Client, gate dependency.Gate) (search.CandidateReader, search.ProjectionWriter, error) {
	if h == nil {
		return nil, nil, errors.New("video search HTTP client is missing")
	}
	hc := *h
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var roots []string
	if s.target != "" {
		for _, u := range s.endpoints {
			roots = append(roots, u+"/v1/targets/"+url.PathEscape(s.target))
		}
	}
	return reader{&client{roots, s.read, &hc, gate}}, writer{&client{roots, s.write, &hc, gate}}, nil
}
func (c *client) Enabled() bool {
	return len(c.roots) > 0 && c.auth.user != "" && c.auth.password != ""
}
func (c *client) begin(ctx context.Context) (context.Context, func(bool), error) {
	if !c.Enabled() {
		return nil, nil, errors.New("video search is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var finish = func(bool) {}
	if c.gate != nil {
		var e error
		ctx, finish, e = c.gate.Begin(ctx)
		if e != nil {
			return nil, nil, e
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	return ctx, func(failed bool) { cancel(); finish(failed) }, nil
}
func (c *client) request(ctx context.Context, method, address string, body []byte, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.SetBasicAuth(c.auth.user, c.auth.password)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return res.StatusCode, fmt.Errorf("video search HTTP %d", res.StatusCode)
	}
	const maxResponse = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return res.StatusCode, err
	}
	if len(raw) > maxResponse || json.Unmarshal(raw, out) != nil {
		return res.StatusCode, errors.New("invalid search response")
	}
	return res.StatusCode, nil
}
func (r reader) Candidates(ctx context.Context, q search.Query) (out search.Candidates, err error) {
	ctx, finish, err := r.begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { finish(err != nil) }()
	payload, err := json.Marshal(struct {
		Keyword string `json:"keyword"`
	}{q.Keyword})
	if err != nil {
		return out, err
	}
	var reply struct {
		Complete bool
		IDs      []int64
	}
	for _, root := range r.roots {
		var status int
		status, err = r.request(ctx, "POST", root+"/candidates", payload, &reply)
		if err == nil || ctx.Err() != nil || status != 0 && status != 502 && status != 503 && status != 504 {
			break
		}
	}
	if err != nil {
		return out, err
	}
	if !reply.Complete || reply.IDs == nil {
		return out, errors.New("incomplete candidate response")
	}
	ids := make([]int64, 0, len(reply.IDs))
	seen := map[int64]bool{}
	for _, id := range reply.IDs {
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return search.Candidates{IDs: ids}, nil
}

type receipt struct {
	ID                        int64
	Operation, State, Receipt string
	Partial                   bool
}
type fields struct {
	Title       json.RawMessage `json:"title,omitempty"`
	Description json.RawMessage `json:"description,omitempty"`
	Category    json.RawMessage `json:"category,omitempty"`
	Tags        json.RawMessage `json:"tags,omitempty"`
}

func (w writer) Publish(ctx context.Context, p search.Projection) error {
	payload, err := json.Marshal(fields{p.Title, p.Description, p.Category, p.Tags})
	if err != nil {
		return err
	}
	return w.mutate(ctx, p.VideoID, "PUT", "publish", payload)
}
func (w writer) Delete(ctx context.Context, id int64) error {
	return w.mutate(ctx, id, "DELETE", "delete", nil)
}

// A pending receipt verifies visibility on the same authority that accepted
// the mutation. An incomplete response never confirms a business review.
func (w writer) mutate(ctx context.Context, id int64, method, op string, body []byte) (err error) {
	ctx, finish, err := w.begin(ctx)
	if err != nil {
		return err
	}
	defer func() { finish(err != nil) }()
	root := w.roots[0]
	var r receipt
	_, err = w.request(ctx, method, root+"/videos/"+strconv.FormatInt(id, 10), body, &r)
	token := r.Receipt
	for err == nil {
		if r.ID != id || r.Operation != op || r.Partial || token != "" && r.Receipt != token {
			return errors.New("mismatched search acknowledgement")
		}
		if r.State == "visible" {
			return nil
		}
		if r.State != "pending" || r.Receipt == "" || r.Receipt != token || token == "." || token == ".." || strings.ContainsAny(token, "/?#") {
			return errors.New("incomplete search acknowledgement")
		}
		timer := time.NewTimer(15 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		r = receipt{}
		_, err = w.request(ctx, "GET", root+"/changes/"+url.PathEscape(token), nil, &r)
	}
	return err
}

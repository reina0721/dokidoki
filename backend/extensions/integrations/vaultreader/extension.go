// Package vaultreader reads text resources over an independently deployed HTTP vault.
package vaultreader

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"io"
	"net/http"
)

type Settings struct {
	Endpoint, Token string
	Bindings        secrets.Bindings
	Budget          dependency.Policy
}

func Load(ctx context.Context, s config.Section) (Settings, error) {
	var c Settings
	var err error
	c.Endpoint, _ = s.Lookup("VAULT_READ_ENDPOINT")
	c.Token, _ = s.Lookup("VAULT_READ_TOKEN")
	if c.Bindings, err = secrets.LoadBindings(s); err != nil {
		return Settings{}, err
	}
	if c.Budget, err = dependency.LoadPolicy(s, "SECRET_READ_DEPENDENCY_POLICY", ""); err != nil {
		return Settings{}, err
	}
	return c, ctx.Err()
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}
type reader struct {
	settings Settings
	client   *http.Client
	gate     dependency.Gate
}

func Bind(in Inputs) (result secrets.Reader, err error) {
	cfg := in.Settings
	cfg.Bindings = cfg.Bindings.Clone()
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "secret.read"}, cfg.Budget)
	if err != nil {
		return nil, err
	}
	var client *http.Client
	if cfg.Endpoint != "" {
		client, err = transport.SameOriginClient(in.Client, cfg.Endpoint)
		if err != nil {
			return nil, &config.FieldError{Field: "VAULT_READ_ENDPOINT"}
		}
		client.Jar = nil
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return reader{cfg, client, gate}, nil
}
func (r reader) Configured() bool { return r.client != nil && r.settings.Token != "" }

var errRead = errors.New("vault text read failed")

func (r reader) ReadResource(ctx context.Context, resource secrets.Resource) (result secrets.Text, err error) {
	if err = ctx.Err(); err != nil {
		return result, err
	}
	selector := r.settings.Bindings[resource]
	if selector == "" {
		return secrets.Text{State: secrets.Unbound}, nil
	}
	if !r.Configured() {
		return result, errRead
	}
	work, finish, err := dependency.Begin(ctx, r.gate)
	if err != nil {
		return result, err
	}
	defer func() { finish(err != nil && ctx.Err() == nil) }()
	body, _ := json.Marshal(struct {
		Selector string `json:"selector"`
	}{selector})
	req, err := http.NewRequestWithContext(work, http.MethodPost, r.settings.Endpoint, bytes.NewReader(body))
	if err != nil {
		return result, errRead
	}
	req.Header.Set("Authorization", "Bearer "+r.settings.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		if work.Err() != nil {
			return result, work.Err()
		}
		return result, errRead
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent, http.StatusNotFound:
		return secrets.Text{State: secrets.Absent}, nil
	case http.StatusOK:
	default:
		return result, errRead
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		if work.Err() != nil {
			return result, work.Err()
		}
		return result, errRead
	}
	var value struct {
		Text *string `json:"text"`
	}
	if json.Unmarshal(raw, &value) != nil || value.Text == nil {
		return result, errRead
	}
	return secrets.Text{State: secrets.Present, Value: *value.Text}, nil
}

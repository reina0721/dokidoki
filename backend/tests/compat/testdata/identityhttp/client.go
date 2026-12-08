// Package identityhttp makes real requests to the generated product using a disposable datastore.
package identityhttp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

type Response struct {
	Code    int
	Body    []byte
	Cookies []*http.Cookie
}

type Client struct {
	t      *testing.T
	ctx    context.Context
	server *fixtures.Server
	store  datastore.Store
}

func Start(t *testing.T, ctx context.Context) *Client {
	t.Helper()
	server := fixtures.StartZeroConfig(t, "dev", nil)
	return &Client{t: t, ctx: ctx, server: server, store: server.DataStore(t)}
}

func (c *Client) Store() datastore.Store { return c.store }

func (c *Client) Send(method, path, body, credentials string) (Response, error) {
	req, err := http.NewRequestWithContext(c.ctx, method, c.server.URL+path, strings.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", credentials)
	res, err := c.server.Client().Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	return Response{Code: res.StatusCode, Body: data, Cookies: res.Cookies()}, err
}

func (c *Client) Call(method, path, body, credentials string) (map[string]any, []*http.Cookie) {
	c.t.Helper()
	wire, err := c.Send(method, path, body, credentials)
	if err != nil || wire.Code != http.StatusOK {
		c.t.Fatalf("%s returned HTTP %d: %v", path, wire.Code, err)
	}
	var reply map[string]any
	if err := json.Unmarshal(wire.Body, &reply); err != nil {
		c.t.Fatal(err)
	}
	return reply, wire.Cookies
}

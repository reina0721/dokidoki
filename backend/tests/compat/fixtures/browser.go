package fixtures

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type BrowserClient struct {
	t      *testing.T
	Client *http.Client
	Server *Server
	Store  datastore.Store
}

func NewBrowserClient(t *testing.T) *BrowserClient {
	t.Helper()
	server := StartZeroConfig(t, "dev", nil)
	store := server.DataStore(t)
	client := server.Client()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar = jar
	return &BrowserClient{t: t, Client: client, Server: server, Store: store}
}

func (d *BrowserClient) Call(method, path string, input any) map[string]any {
	d.t.Helper()
	var b bytes.Buffer
	if input != nil {
		if err := json.NewEncoder(&b).Encode(input); err != nil {
			d.t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(d.t.Context(), method, d.Server.URL+path, &b)
	if err != nil {
		d.t.Fatal(err)
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := d.Client.Do(req)
	if err != nil {
		d.t.Fatal(err)
	}
	defer resp.Body.Close()
	var result map[string]any
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		d.t.Fatalf("%s %s status %d", method, path, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			d.t.Fatalf("%s %s decode error: %v", method, path, err)
		}
	}
	return result
}

func (d *BrowserClient) OK(method, path string, input any) map[string]any {
	d.t.Helper()
	r := d.Call(method, path, input)
	if r["success"] != true {
		d.t.Fatalf("%s %s: %v", method, path, r["message"])
	}
	return r
}

package vaultreader

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVaultSelectsTwoResourcesAndCancelsOneInflightRead(t *testing.T) {
	entered := make(chan struct{})
	stopped := make(chan struct{})
	reads := make(chan string, 4)
	peer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Selector string }
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
			t.Error(e)
			return
		}
		reads <- in.Selector
		switch in.Selector {
		case "a":
			w.Write([]byte(`{"text":""}`))
		case "b":
			w.WriteHeader(404)
		case "wait":
			close(entered)
			<-r.Context().Done()
			close(stopped)
		default:
			t.Error("unexpected selector")
		}
	}))
	defer peer.Close()
	mapping := secrets.Bindings{"first": "a", "second": "b", "waiting": "wait", "empty": ""}
	reader, e := Bind(Inputs{Settings: Settings{Endpoint: peer.URL, Token: "test", Bindings: mapping}, Client: peer.Client()})
	if e != nil {
		t.Fatal(e)
	}
	mapping["first"] = "not-selected"
	for _, v := range []struct {
		id    secrets.Resource
		state secrets.State
	}{{"first", secrets.Present}, {"second", secrets.Absent}, {"unknown", secrets.Unbound}, {"empty", secrets.Unbound}} {
		value, e := reader.ReadResource(t.Context(), v.id)
		if e != nil || value.State != v.state || value.Value != "" {
			t.Fatal(v.id, value.State, e)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() { _, e := reader.ReadResource(ctx, "waiting"); result <- e }()
	<-entered
	cancel()
	if e := <-result; !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	<-stopped
	close(reads)
	var got []string
	for name := range reads {
		got = append(got, name)
	}
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "wait" {
		t.Fatal("logical selection or attempt count changed")
	}
}

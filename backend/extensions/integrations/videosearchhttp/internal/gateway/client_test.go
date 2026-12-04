package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	search "github.com/reina0721/dokidoki/backend/contracts/infra/videosearch"
)

func TestGatewayPreservesProjectionShapeAndVerifiesReceiptIdentity(t *testing.T) {
	var wrongReceipt atomic.Bool
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		want := "write"
		if r.URL.Path == "/v1/targets/main/candidates" {
			want = "read"
		}
		if !ok || user != want || pass != "credential" {
			t.Errorf("unexpected principal for %s", r.URL.Path)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/targets/main/candidates":
			var q struct{ Keyword string }
			if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Keyword != "song" {
				t.Errorf("candidate request %v %v", q, err)
			}
			json.NewEncoder(w).Encode(map[string]any{"complete": true, "ids": []int64{8, 3, 8}})
		case "PUT /v1/targets/main/videos/7":
			var fields map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&fields); err != nil || len(fields) != 2 || string(fields["title"]) != "null" || string(fields["tags"]) != "[]" {
				t.Errorf("projection changed absent/null/array values: %v %v", fields, err)
			}
			w.WriteHeader(http.StatusAccepted)
			json.NewEncoder(w).Encode(map[string]any{"id": 7, "operation": "publish", "state": "pending", "receipt": "initial"})
		case "GET /v1/targets/main/changes/initial":
			token := "initial"
			if wrongReceipt.Load() {
				token = "unrelated"
			}
			json.NewEncoder(w).Encode(map[string]any{"id": 7, "operation": "publish", "state": "visible", "receipt": token})
		case "DELETE /v1/targets/main/videos/7":
			json.NewEncoder(w).Encode(map[string]any{"id": 9, "operation": "delete", "state": "visible"})
		default:
			t.Errorf("unrecognized request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer peer.Close()
	reader, writer, err := New(Settings{endpoints: []string{peer.URL}, target: "main", read: credential{"read", "credential"}, write: credential{"write", "credential"}}, peer.Client(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.Candidates(t.Context(), search.Query{Keyword: "song"})
	if err != nil || !slices.Equal(got.IDs, []int64{8, 3}) {
		t.Fatalf("ranked candidates = %v, %v", got, err)
	}
	p := search.Projection{VideoID: 7, Title: json.RawMessage("null"), Tags: json.RawMessage("[]")}
	wrongReceipt.Store(true)
	if err = writer.Publish(t.Context(), p); err == nil {
		t.Fatal("accepted another mutation's receipt")
	}
	wrongReceipt.Store(false)
	if err = writer.Publish(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if err = writer.Delete(t.Context(), 7); err == nil {
		t.Fatal("accepted the deletion of another logical video")
	}
}

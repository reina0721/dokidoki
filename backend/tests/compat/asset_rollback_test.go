package compat_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// The regular suite seeds the same historical state. The release drill sets the
// previous server binary and exercises the historical request through its own listener.
func oldAssetWrite(t *testing.T, ctx context.Context, db *mongo.Database) {
	t.Helper()
	const value = "https://old-writer.invalid/hidden"
	old := os.Getenv("DOKIDOKI_TEST_PRE_ASSET_SERVER")
	if old == "" {
		if _, err := db.Collection("user-infos").UpdateOne(ctx, bson.M{"UUID": "actor-17"}, bson.M{"$set": bson.M{"avatar": value}}); err != nil {
			t.Fatal(err)
		}
		return
	}
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := socket.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	socket.Close()
	child, stop := context.WithTimeout(ctx, 30*time.Second)
	cmd := exec.CommandContext(child, old)
	cmd.Dir = t.TempDir()
	cmd.Env = append(testcheckout.RuntimeEnv(), "SERVER_TLS_MODE=proxy", "SERVER_ENV=stg", "SERVER_HOST=127.0.0.1", "SERVER_PORT="+port, "MONGODB_NAME="+db.Name(), "MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "LOG_LEVEL=error")
	if err = cmd.Start(); err != nil {
		stop()
		t.Fatal(err)
	}
	defer func() { stop(); cmd.Wait() }()
	client := &http.Client{Timeout: 2 * time.Second}
	base := "http://" + addr
	for {
		r, e := http.NewRequestWithContext(child, "GET", base+"/readyz", nil)
		if e != nil {
			t.Fatal(e)
		}
		resp, e := client.Do(r)
		if e == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		select {
		case <-child.Done():
			t.Fatal("previous release did not become ready")
		case <-time.After(50 * time.Millisecond):
		}
	}
	cookie := "uuid=actor-17; uid=17; token=fixture-token17"
	status, _, body, err := testsupport.RequestWithHeaders(ctx, client, base, "GET", "/user/avatar/preUpload", "", cookie)
	var signed struct{ Success bool }
	if err != nil || status != 200 || json.Unmarshal(body, &signed) != nil || signed.Success {
		t.Fatal("previous release issued a ticket while signing was paused", status, err)
	}
	payload, _ := json.Marshal(map[string]string{"username": "User17", "avatar": value})
	status, _, body, err = testsupport.RequestWithHeaders(ctx, client, base, "POST", "/user/update/info", string(payload), cookie)
	var result struct{ Success bool }
	if err != nil || status != 200 || json.Unmarshal(body, &result) != nil || !result.Success {
		t.Fatal("previous release profile write failed", status, err)
	}
	n, err := db.Collection("user-infos").CountDocuments(ctx, bson.M{"UUID": "actor-17", "avatar": value})
	if err != nil || n != 1 {
		t.Fatal("previous binary did not commit its existing representation", n, err)
	}
	t.Log("previous server stopped issuing tickets and committed its historical profile field")
}

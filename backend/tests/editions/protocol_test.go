package editions_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAlternativeSecretAndMailProtocols(t *testing.T) {
	binary := buildEditionCommand(t, "sqlite", "server", "serverfull", filepath.Join("testdata", "sqlite", "protocol-server.json"), []string{"extensions/integrations/vaultreader", "extensions/integrations/httpmail"})
	for _, kind := range []string{"secret", "mail"} {
		t.Run(kind, func(t *testing.T) { checkSecretMailReplacement(t, kind, binary) })
	}
}
func checkSecretMailReplacement(t *testing.T, kind, binary string) {
	t.Helper()
	const route = "/secret/getStgEnvBackEndSecret"
	const testToken = "isolated-transport-key"
	var mode atomic.Int32
	var calls atomic.Int32
	var receiptID atomic.Value
	database := identityStorage(t, "sqlite")
	peer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(403)
			t.Error("peer authentication failed")
			return
		}
		calls.Add(1)
		if r.URL.Path == "/vault" && kind == "secret" {
			var request struct{ Selector string }
			if json.NewDecoder(r.Body).Decode(&request) != nil || request.Selector != "stage-v2" {
				t.Error("vault selector differs")
				w.WriteHeader(400)
				return
			}
			switch mode.Load() {
			case 1:
				w.WriteHeader(404)
			case 2:
				io.WriteString(w, `{"text":""}`)
			case 3:
				io.WriteString(w, `{"text":"{}"}`)
			case 4:
				http.Error(w, "private-refusal", 403)
			default:
				io.WriteString(w, `{"text":"{\"n\":9007199254740993,\"first\":null}"}`)
			}
			return
		}
		if r.URL.Path != "/mail" || kind != "mail" {
			w.WriteHeader(404)
			t.Error("unexpected protocol")
			return
		}
		var msg struct{ From, To, Subject, HTML string }
		if e := json.NewDecoder(r.Body).Decode(&msg); e != nil || msg.From != "sender@example.test" || !strings.HasPrefix(msg.Subject, "DokiDoki") {
			t.Error("unexpected rendered message")
			return
		}
		reserved := database.state(msg.To, "")
		var pending []string
		for _, receipt := range reserved.Receipts {
			if receipt.Outcome == "reserved" {
				pending = append(pending, receipt.ID)
			}
		}
		if len(reserved.Code) != 6 || !strings.Contains(msg.HTML, ">"+reserved.Code+"<") || len(pending) != 1 {
			t.Error("message preceded reservation commit")
			return
		}
		receiptID.Store(pending[0])
		switch mode.Load() {
		case 1:
			w.WriteHeader(422)
		case 2:
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
		default:
			w.WriteHeader(202)
			io.WriteString(w, `{"state":"queued","receipt":"accepted-1"}`)
		}
	}))
	defer peer.Close()
	ca := filepath.Join(t.TempDir(), "peer.pem")
	if e := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: peer.Certificate().Raw}), 0600); e != nil {
		t.Fatal(e)
	}
	env := append([]string{}, database.Writer...)
	env = append(env, "SSL_CERT_FILE="+ca, "MAIL_HTTP_ENDPOINT="+peer.URL+"/mail", "MAIL_HTTP_TOKEN="+testToken, "MAIL_FROM_ADDRESS=sender@example.test", "VAULT_READ_ENDPOINT="+peer.URL+"/vault", "VAULT_READ_TOKEN="+testToken, `SECRET_RESOURCE_BINDINGS={"console.staging-backend":"stage-v2","other.binding":"another"}`, "ADMISSION_ALLOWED_ORIGINS=https://identity.example", "CORS_ALLOWED_ORIGINS=https://identity.example")
	c, url, stop := siteprocess.StartWithReadiness(t, binary, t.TempDir(), env, http.StatusOK)
	defer stop()
	site := identitySite{c, url}
	if kind == "mail" {
		for i, want := range []string{"accepted", "rejected", "unknown"} {
			mode.Store(int32(i))
			email := fmt.Sprintf("letter%d@example.test", i)
			site.call(t, i == 0, http.MethodPost, "/user/sendGeneralEmailVerificationCode", fmt.Sprintf(`{"email":%q,"exclusiveBusinessName":"registration"}`, email), "")
			state := database.state(email, "")
			var observed receiptState
			for _, receipt := range state.Receipts {
				if receipt.ID == receiptID.Load() {
					observed = receipt
				}
			}
			if len(state.Receipts) != i+1 || observed.Outcome != want || observed.Open != (want == "unknown") || calls.Load() != int32(i+1) {
				t.Fatal("receipt mismatch", want, state.Receipts, calls.Load())
			}
		}
		return
	}
	sqlDB, e := sql.Open("sqlite", strings.TrimPrefix(database.Writer[0], "SQLITE_PATH="))
	if e != nil {
		t.Fatal(e)
	}
	defer sqlDB.Close()
	for _, stmt := range []string{`INSERT INTO accounts(uuid,uid,token,roles_form) VALUES('reader',77,'active','array')`, `INSERT INTO account_role VALUES('reader','secret-reader',0)`, `INSERT INTO rbac_roles(uuid,name) VALUES('r','secret-reader')`, `INSERT INTO rbac_role_paths SELECT row_id,0,'/secret/getStgEnvBackEndSecret' FROM rbac_roles WHERE name='secret-reader'`} {
		if _, e = sqlDB.Exec(stmt); e != nil {
			t.Fatal(e)
		}
	}
	request := func(method, path, cookie string) (int, string) {
		t.Helper()
		req, e := http.NewRequestWithContext(context.Background(), method, url+path, nil)
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Origin", "https://identity.example")
		res, e := c.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		body, e := io.ReadAll(res.Body)
		if e != nil {
			t.Fatal(e)
		}
		return res.StatusCode, string(body)
	}
	for _, v := range []struct{ method, path, wire string }{{"GET", "/?something=Beautiful", "Hello Beautiful World"}, {"HEAD", "/02/koa/hello", ""}, {"GET", "/healthz", `{"status":"ok"}`}, {"GET", "/readyz", `{"status":"ready"}`}} {
		status, body := request(v.method, v.path, "")
		if status != 200 || body != v.wire {
			t.Fatal(v.path, status, body)
		}
	}
	request("GET", route, "uuid=reader; token=stale")
	if calls.Load() != 0 {
		t.Fatal("unauthorized request contacted vault")
	}
	const invalid = "{\"success\":false,\"message\":\"获取预生产环境后端环境变量机密时出错，解析 JSON 失败\",\"result\":{}}\n"
	wants := []string{"{\"success\":true,\"message\":\"获取预生产环境后端环境变量机密成功\",\"result\":{\"envs\":{\"first\":null,\"n\":9007199254740993}}}\n", invalid, invalid, "{\"success\":true,\"message\":\"获取预生产环境后端环境变量机密成功\",\"result\":{\"envs\":{}}}\n", "{\"success\":false,\"message\":\"获取预生产环境后端环境变量机密时出错，获取数据失败\",\"result\":{}}\n"}
	for i, want := range wants {
		mode.Store(int32(i))
		status, body := request("GET", route, "uuid=reader; token=active")
		if status != 200 || body != want || calls.Load() != int32(i+1) {
			t.Fatal(status, body, calls.Load())
		}
	}
}

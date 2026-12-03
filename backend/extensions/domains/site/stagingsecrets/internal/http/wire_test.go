package endpoint

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/read"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
)

type materialReader struct {
	configured bool
	physical   string
	raw        string
	failure    error
	calls      int
}

func (m *materialReader) Configured() bool { return m.configured }
func (m *materialReader) ReadResource(_ context.Context, resource secrets.Resource) (secrets.Text, error) {
	if resource != "console.staging-backend" {
		return secrets.Text{}, errors.New("unexpected resource")
	}
	if m.physical == "" {
		return secrets.Text{State: secrets.Unbound}, nil
	}
	m.calls++
	return secrets.Text{State: secrets.Present, Value: m.raw}, m.failure
}

// The console reads this historical envelope over HTTPS. Check the newline,
// absent envs on failure, header values and actual provider invocations.
func TestConsoleSecretHTTPSProjection(t *testing.T) {
	for _, tc := range []struct {
		label, env, name, token string
		active                  bool
		raw                     string
		failure                 error
		calls                   int
		body                    string
	}{
		{"environment", "stg", "fixture-name", "current", true, "", nil, 0, `{"success":false,"message":"获取预生产环境后端环境变量机密失败，连接的后端并非生产或本地环境","result":{}}`},
		{"unconfigured", "prod", "fixture-name", "current", false, "", nil, 0, `{"success":false,"message":"获取预生产环境后端环境变量机密失败，未连接 AWS Secret Manage","result":{}}`},
		{"stale", "dev", "fixture-name", "stale", true, "", nil, 0, `{"success":false,"message":"获取预生产环境后端环境变量机密失败，用户 Token 校验未通过","result":{}}`},
		{"missing name", "dev", "", "current", true, "", nil, 0, `{"success":false,"message":"获取预生产环境后端环境变量机密失败，环境变量中未提供机密名","result":{}}`},
		{"upstream", "dev", "fixture-name", "current", true, "", errors.New("private upstream diagnostic"), 1, `{"success":false,"message":"获取预生产环境后端环境变量机密时出错，获取数据失败","result":{}}`},
		{"invalid", "dev", "fixture-name", "current", true, "[]", nil, 1, `{"success":false,"message":"获取预生产环境后端环境变量机密时出错，解析 JSON 失败","result":{}}`},
		{"present empty", "dev", "fixture-name", "current", true, "{}", nil, 1, `{"success":true,"message":"获取预生产环境后端环境变量机密成功","result":{"envs":{}}}`},
		{"present fields", "prod", "fixture-name", "current", true, `{"b":false,"a":null}`, nil, 1, `{"success":true,"message":"获取预生产环境后端环境变量机密成功","result":{"envs":{"a":null,"b":false}}}`},
	} {
		t.Run(tc.label, func(t *testing.T) {
			input := &materialReader{configured: tc.active, physical: tc.name, raw: tc.raw, failure: tc.failure}
			server := httptest.NewTLSServer(Handler(read.New(tc.env, input), &secretIdentity{allowed: true}, wiretest.JSON(t)))
			defer server.Close()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/secret/getStgEnvBackEndSecret", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.AddCookie(&http.Cookie{Name: "uuid", Value: "console-user"})
			req.AddCookie(&http.Cookie{Name: "token", Value: tc.token})
			res, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil || res.StatusCode != 200 || res.TLS == nil || string(body) != tc.body+"\n" || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Content-Type") != "application/json; charset=utf-8" || len(res.Cookies()) != 0 || input.calls != tc.calls {
				t.Fatalf("console projection changed, status %d, headers %v, calls %d, body %q", res.StatusCode, res.Header, input.calls, body)
			}
		})
	}
}

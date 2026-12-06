package extlink

import (
	"context"
	"errors"
	"testing"
)

type fakeDNS map[string][]string

func (f fakeDNS) LookupTXT(_ context.Context, name string) ([]string, error) {
	if recs, ok := f[name]; ok {
		return recs, nil
	}
	return nil, errors.New("no such host")
}

type fakeFetchFunc func(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (int, string, []byte, error)

func (f fakeFetchFunc) Fetch(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (int, string, []byte, error) {
	return f(ctx, rawURL, headers, maxBytes)
}

func TestValidateHTTPSURL(t *testing.T) {
	if _, err := ValidateHTTPSURL("http://example.com"); err == nil {
		t.Fatal("expected http:// to be rejected")
	}
	if _, err := ValidateHTTPSURL("https://user:pass@example.com"); err == nil {
		t.Fatal("expected embedded credentials to be rejected")
	}
	u, err := ValidateHTTPSURL("https://creator.example/me")
	if err != nil || u.String() != "https://creator.example/me" {
		t.Fatalf("unexpected valid https URL result: %v %v", u, err)
	}
}

func TestVerifyDNSTXT(t *testing.T) {
	v := Verifier{
		Resolver: fakeDNS{
			"_dokidoki-verify.sub.example": {"dokidoki-verify=tok123"},
			"apex.example":                 {"v=spf1 -all", "dokidoki-verify=apex456"},
		},
	}
	ok, err := v.VerifyDNSTXT(context.Background(), "https://sub.example/about", "tok123")
	if err != nil || !ok {
		t.Fatalf("expected subdomain TXT match: ok=%v err=%v", ok, err)
	}
	ok, err = v.VerifyDNSTXT(context.Background(), "https://apex.example", "apex456")
	if err != nil || !ok {
		t.Fatalf("expected apex TXT match: ok=%v err=%v", ok, err)
	}
	ok, err = v.VerifyDNSTXT(context.Background(), "https://apex.example", "wrong")
	if err != nil || ok {
		t.Fatalf("expected wrong token mismatch: ok=%v err=%v", ok, err)
	}
}

func TestVerifyRelMe(t *testing.T) {
	htmlBody := `<!doctype html><html><head>
		<link rel="noopener me" href="https://doki.example/@Alice/" />
	</head><body><a rel="nofollow" href="https://other.example">Other</a></body></html>`

	v := Verifier{
		ServerRootURL: "https://doki.example",
		HTTPClient: fakeFetchFunc(func(_ context.Context, rawURL string, _ map[string]string, _ int64) (int, string, []byte, error) {
			return 200, rawURL, []byte(htmlBody), nil
		}),
	}
	ok, err := v.VerifyRelMe(context.Background(), "https://blog.example", 42, "alice")
	if err != nil || !ok {
		t.Fatalf("expected rel=me match via @username: ok=%v err=%v", ok, err)
	}

	vUID := Verifier{
		ServerRootURL: "https://doki.example/",
		HTTPClient: fakeFetchFunc(func(_ context.Context, rawURL string, _ map[string]string, _ int64) (int, string, []byte, error) {
			return 200, rawURL, []byte(`<a rel="me" href="https://doki.example:443/users/42">Profile</a>`), nil
		}),
	}
	ok, err = vUID.VerifyRelMe(context.Background(), "https://blog.example", 42, "alice")
	if err != nil || !ok {
		t.Fatalf("expected rel=me match via /users/{uid}: ok=%v err=%v", ok, err)
	}

	ok, err = vUID.VerifyRelMe(context.Background(), "https://blog.example", 99, "bob")
	if err != nil || ok {
		t.Fatalf("expected rel=me mismatch for different user: ok=%v err=%v", ok, err)
	}
}

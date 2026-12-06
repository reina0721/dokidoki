package realname_test

import (
	"errors"
	"net/http"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	realnamecontract "github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	realnameext "github.com/reina0721/dokidoki/backend/extensions/integrations/realname"
)

func TestBindDisabledAndSandboxModes(t *testing.T) {
	cfg, err := realnameext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	p, err := realnameext.Bind(realnameext.Inputs{Settings: cfg, Client: &http.Client{}})
	if err != nil {
		t.Fatalf("Bind default: %v", err)
	}
	if _, err := p.Verify(t.Context(), realnamecontract.Request{
		FullName:       "Alice",
		DocumentType:   "passport",
		DocumentNumber: "E12345678",
	}); !errors.Is(err, realnamecontract.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable in default disabled mode, got %v", err)
	}

	sandboxCfg, err := realnameext.Load(t.Context(), configport.Values{
		"REALNAME_PROVIDER_MODE": "sandbox",
	})
	if err != nil {
		t.Fatalf("Load sandbox: %v", err)
	}
	sp, err := realnameext.Bind(realnameext.Inputs{Settings: sandboxCfg, Client: &http.Client{}})
	if err != nil {
		t.Fatalf("Bind sandbox: %v", err)
	}
	res, err := sp.Verify(t.Context(), realnamecontract.Request{
		FullName:       "Alice",
		DocumentType:   "passport",
		DocumentNumber: "E12345678",
	})
	if err != nil || !res.Verified || !res.Adult {
		t.Fatalf("sandbox Verify = (%+v, %v)", res, err)
	}
}

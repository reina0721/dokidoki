package captcha_test

import (
	"testing"

	captchacontract "github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	captchaext "github.com/reina0721/dokidoki/backend/extensions/integrations/captcha"
)

func TestLoadAndBindDefaultBuiltin(t *testing.T) {
	cfg, err := captchaext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	v, err := captchaext.Bind(captchaext.Inputs{Settings: cfg})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	res, err := v.Verify(t.Context(), captchacontract.VerifyRequest{Token: "dev-token"})
	if err != nil || !res.Passed || res.Provider != "builtin" {
		t.Fatalf("Verify = (%+v, %v)", res, err)
	}
}

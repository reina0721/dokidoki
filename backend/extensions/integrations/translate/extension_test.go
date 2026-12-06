package translate_test

import (
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	translatecontract "github.com/reina0721/dokidoki/backend/contracts/infra/translate"
	translateext "github.com/reina0721/dokidoki/backend/extensions/integrations/translate"
)

func TestLoadAndBindDefaultSandbox(t *testing.T) {
	cfg, err := translateext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	tr, err := translateext.Bind(translateext.Inputs{Settings: cfg})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	res, err := tr.Translate(t.Context(), translatecontract.Request{
		Text:       "Hello",
		TargetLang: "zh-Hans",
	})
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	if res.TranslatedText != "[zh-Hans] Hello" || res.Provider != "sandbox" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

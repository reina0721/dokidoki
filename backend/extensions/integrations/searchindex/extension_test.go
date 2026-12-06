package searchindex_test

import (
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	searchindexext "github.com/reina0721/dokidoki/backend/extensions/integrations/searchindex"
)

func TestLoadAndBindDefaultDisabled(t *testing.T) {
	cfg, err := searchindexext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	c, err := searchindexext.Bind(searchindexext.Inputs{Settings: cfg})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if c.Enabled() {
		t.Fatal("expected Enabled() == false by default")
	}
}

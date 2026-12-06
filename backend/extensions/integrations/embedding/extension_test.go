package embedding_test

import (
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	embeddingext "github.com/reina0721/dokidoki/backend/extensions/integrations/embedding"
)

func TestLoadAndBindDefaultLocalFallback(t *testing.T) {
	cfg, err := embeddingext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	emb, err := embeddingext.Bind(embeddingext.Inputs{Settings: cfg})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if emb.Dimensions() != 64 {
		t.Fatalf("Dimensions = %d, want 64", emb.Dimensions())
	}
	vecs, err := emb.Embed(t.Context(), []string{"dokidoki"})
	if err != nil || len(vecs) != 1 || len(vecs[0]) != 64 {
		t.Fatalf("Embed = (%d vecs, %v)", len(vecs), err)
	}
}

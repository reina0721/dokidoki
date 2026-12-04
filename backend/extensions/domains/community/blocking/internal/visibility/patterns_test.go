package visibility

import (
	"math"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

func TestBlockFilterTagParsingAndKeywordEscaping(t *testing.T) {
	active := contentBlockRules{}
	for _, s := range []string{" +7suffix", "-2.8", "0x10", "dog", ""} {
		if err := active.add(rules.BlockTag, &s); err != nil {
			t.Fatal(err)
		}
	}
	if err := active.add(rules.BlockTag, nil); err != nil {
		t.Fatal(err)
	}
	if len(active.tags) != 6 || !reflect.DeepEqual(active.tags[:3], []float64{7, -2, 0}) ||
		!math.IsNaN(active.tags[3]) || !math.IsNaN(active.tags[4]) || active.tags[5] != -1 {
		t.Fatalf("stored tag values decoded as %v", active.tags)
	}
	keyword := `[ad.*\`
	if err := active.add(rules.BlockKeyword, &keyword); err != nil || active.keywords[0] != `\[ad\.\*\\` {
		t.Fatalf("quoted keywords %v, error %v", active.keywords, err)
	}
	if err := active.add(rules.BlockKeyword, nil); err == nil {
		t.Error("missing keyword accepted as a match-all pattern")
	}
}

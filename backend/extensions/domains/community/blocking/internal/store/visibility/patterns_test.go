package visibility

import (
	"math"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

func TestBlockFilterTagParsingAndKeywordEscaping(t *testing.T) {
	active := rules.Stored{}
	for _, s := range []string{" +7suffix", "-2.8", "0x10", "dog", ""} {
		if err := active.Add(rules.BlockTag, &s); err != nil {
			t.Fatal(err)
		}
	}
	if err := active.Add(rules.BlockTag, nil); err != nil {
		t.Fatal(err)
	}
	facts := active.Facts("viewer")
	if len(facts.Tags) != 6 || !reflect.DeepEqual(facts.Tags[:3], []float64{7, -2, 0}) ||
		!math.IsNaN(facts.Tags[3]) || !math.IsNaN(facts.Tags[4]) || facts.Tags[5] != -1 {
		t.Fatalf("stored tag values decoded as %v", facts.Tags)
	}
	keyword := `[ad.*\`
	if err := active.Add(rules.BlockKeyword, &keyword); err != nil || active.Facts("viewer").Keywords[0] != `\[ad\.\*\\` {
		t.Fatalf("quoted keywords %v, error %v", active.Facts("viewer").Keywords, err)
	}
	if err := active.Add(rules.BlockKeyword, nil); err == nil {
		t.Error("missing keyword accepted as a match-all pattern")
	}
}

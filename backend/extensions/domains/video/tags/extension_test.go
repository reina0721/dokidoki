package tags

import (
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBlockListJoinUsesStoredTagID(t *testing.T) {
	read, _, err := RegisterProjections()
	if err != nil {
		t.Fatal(err)
	}
	want := bson.M{"$lookup": bson.M{"from": "video-tags", "localField": "tagIdInt", "foreignField": "tagId", "as": "item"}}
	first := read.BlockTagLookup()
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("block list projection %+v", first)
	}
	delete(first, "$lookup")
	if !reflect.DeepEqual(read.BlockTagLookup(), want) {
		t.Fatal("mutating one request changed the next projection")
	}
}

type searchConfig map[string]string

func (v searchConfig) Lookup(k string) (string, bool) { s, ok := v[k]; return s, ok }
func TestSearchBudgetRequiresPositiveDurationAndOmitsInputFromErrors(t *testing.T) {
	const key = "TAG_SEARCH_QUERY_TIMEOUT"
	for raw, want := range map[string]time.Duration{"": 0, "250ms": 250 * time.Millisecond} {
		cfg, err := LoadSearch(t.Context(), searchConfig{key: raw})
		if err != nil || cfg.Timeout != want {
			t.Fatal(cfg, err)
		}
	}
	for _, raw := range []string{"0s", "-1ns", "input-sentinel", "9000000000000000000h"} {
		if _, err := LoadSearch(t.Context(), searchConfig{key: raw}); err == nil || err.Error() != "invalid configuration field "+key {
			t.Fatal("unexpected diagnostic")
		}
	}
}

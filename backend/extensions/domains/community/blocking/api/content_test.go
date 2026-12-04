package api_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

func TestStoredRulesRetainNullableRestrictionsAndViewer(t *testing.T) {
	var stored rules.Stored
	anonymous := stored.Facts("")
	if anonymous.Viewer != "" || anonymous.Authors == nil || anonymous.Expressions == nil || anonymous.Tags != nil || anonymous.Keywords != nil {
		t.Fatalf("anonymous restrictions %#v", anonymous)
	}
	author := "author"
	for _, input := range []struct {
		kind  rules.BlockKind
		value *string
	}{
		{rules.BlockUser, &author}, {rules.BlockHide, nil}, {rules.BlockRegex, nil},
	} {
		if err := stored.Add(input.kind, input.value); err != nil {
			t.Fatal(err)
		}
	}
	author = "other"
	var facts api.RuleSet = stored.Facts("viewer")
	if facts.Viewer != "viewer" || len(facts.Authors) != 2 || facts.Authors[0] == nil || *facts.Authors[0] != "author" || facts.Authors[1] != nil || len(facts.Expressions) != 1 || facts.Expressions[0] != nil {
		t.Fatalf("stored restrictions %#v", facts)
	}
	if got := stored.RegexWork(); got != "unknown" {
		t.Fatalf("missing expression classified %q", got)
	}
}

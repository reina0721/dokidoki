package visibility

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"strings"
	"testing"
)

func TestPersonalizedTextMatcherHonorsUnicodeLookaroundAndErrors(t *testing.T) {
	rules := api.RuleSet{Viewer: "viewer", Authors: []*string{nil, new("hidden")}, Keywords: []string{"猫"}, Expressions: []*string{new(`(?<=tag:)(\p{L}+)-\1$`)}}
	match, e := (Policy{}).CompileContentText(rules)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		author, text *string
		visible      bool
	}{{nil, new("any"), false}, {new("hidden"), nil, false}, {new("ok"), new("猫!"), false}, {new("ok"), new("tag:Å-å"), false}, {new("ok"), new("tag:Å-b"), true}, {new("ok"), nil, true}} {
		got, e := match(v.author, v.text)
		if e != nil || got != v.visible {
			t.Fatal(v, got, e)
		}
	}
	for _, patterns := range [][]*string{{nil}, {new("(")}} {
		rules.Expressions = patterns
		if _, e = (Policy{}).CompileContentText(rules); e == nil {
			t.Fatal("invalid expression accepted")
		}
	}
	rules.Expressions = []*string{new(`^(a+)+$`)}
	match, e = (Policy{}).CompileContentText(rules)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = match(new("ok"), new(strings.Repeat("a", 2000)+"!")); e == nil {
		t.Fatal("expected bounded evaluation failure")
	}
}

package rules_test

import (
	"context"
	"encoding/json"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"github.com/reina0721/dokidoki/backend/tests/support/validationtest"
)

func TestBlockWriteInputs(t *testing.T) {
	for _, test := range []struct {
		value          string
		keyword, valid bool
	}{
		{" 文/字 云  ", true, true}, {":;<=>[]+", true, true}, {" a\ufeff", true, true},
		{"\u0085", true, false}, {"\ufeff\u00a0", false, false}, {"a^", true, false},
		{strings.Repeat("猫", 30), true, true}, {strings.Repeat("猫", 31), true, false},
		{strings.Repeat("🎵", 15), false, true}, {strings.Repeat("🎵", 16), false, false}, {"🎵", true, false},
	} {
		if got := rules.ValidBlockText(test.value, test.keyword); got != test.valid {
			t.Errorf("text validity of %q = %v, want %v", test.value, got, test.valid)
		}
	}
	s := mutation.Actions{Patterns: validationtest.Patterns()}
	value := 1.125
	tag := rules.BlockMutation{Kind: rules.BlockTag}
	if valid, _ := rules.Target(s.Patterns, &tag, rules.BlockWriteInput{TagID: &value}); !valid || tag.Value != "1.125" {
		t.Fatal("numeric tag stored as", tag.Value)
	}
	zero := 0.0
	// All cases below return at validation before database access.
	for _, c := range []struct {
		kind   rules.BlockKind
		remove bool
		body   rules.BlockWriteInput
		unsafe bool
	}{
		{rules.BlockUser, false, rules.BlockWriteInput{BlockUID: &zero}, false},
		{rules.BlockTag, false, rules.BlockWriteInput{}, false},
		{rules.BlockRegex, false, rules.BlockWriteInput{Regex: "["}, false},
		{rules.BlockRegex, false, rules.BlockWriteInput{Regex: "(a+)+"}, true},
		{rules.BlockKeyword, false, rules.BlockWriteInput{Keyword: "(a+)+"}, false},
		{rules.BlockRegex, true, rules.BlockWriteInput{Regex: "["}, false},
	} {
		resp := wire.RenderChange(t.Context(), s.Write(context.Background(), "", "", c.kind, c.remove, c.body))
		data, err := json.Marshal(resp)
		hasFlag := c.kind == rules.BlockRegex && !c.remove
		if err != nil || resp.Success || resp.Message == "" || (resp.UnsafeRegex != nil) != hasFlag ||
			(hasFlag && *resp.UnsafeRegex != c.unsafe) || (strings.Contains(string(data), "unsafeRegex") != hasFlag) {
			t.Errorf("%s remove=%v result=%s, err=%v", c.kind, c.remove, data, err)
		}
	}
	for _, kind := range []rules.BlockKind{rules.BlockRegex, rules.BlockKeyword} {
		m := rules.BlockMutation{Kind: kind, Remove: true}
		valid, safe := rules.Target(s.Patterns, &m, rules.BlockWriteInput{Regex: "(a+)+", Keyword: "(a+)+"})
		if !valid || !safe {
			t.Fatal("stored rule should remain removable", kind)
		}
	}
}

type brokenLockReason struct{}

func (*brokenLockReason) Error() string             { panic("private error") }
func (*brokenLockReason) AccountLockReason() string { panic("external reason") }

type brokenLockMatcher struct{}

func (*brokenLockMatcher) Error() string { panic("private error") }
func (*brokenLockMatcher) As(any) bool   { panic("external matcher") }

func TestBrokenAccountLockReasonKeepsOriginalTransactionError(t *testing.T) {
	for _, err := range []error{new(brokenLockReason), new(brokenLockMatcher)} {
		if rules.AccountLockError(err) != err {
			t.Fatal("replaced original lock error")
		}
	}
}

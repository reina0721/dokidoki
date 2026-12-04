package rules_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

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

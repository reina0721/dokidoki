package read

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type reader func(context.Context, string) (string, bool, error)

func (reader) Configured() bool                                              { return true }
func (f reader) GetString(c context.Context, s string) (string, bool, error) { return f(c, s) }
func TestStagingEnvelopesAndProviderErrors(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name, raw   string
		present, ok bool
		err         error
	}{
		{"valid", `{"PORT":"30000"}`, true, true, nil}, {"empty", "{}", true, true, nil}, {"absent", "", false, false, nil}, {"unreadable", "private-value", true, false, nil}, {"null", "null", true, false, nil}, {"array", "[]", true, false, nil}, {"upstream", "", false, false, errors.New("private-value")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			s := New("prod", "staging", reader(func(got context.Context, name string) (string, bool, error) {
				calls++
				if got != ctx || name != "staging" {
					t.Fatal("lost context or name")
				}
				return tc.raw, tc.present, tc.err
			}))
			m, err := s.Staging(ctx)
			if calls != 1 || (err == nil) != tc.ok || err != nil && strings.Contains(err.Error(), "private-value") {
				t.Fatalf("wrong result: %v", err)
			}
			if tc.ok && (m == nil || tc.name == "valid" && string(m["PORT"]) != `"30000"`) {
				t.Fatal("wrong object")
			}
		})
	}
	unavailable := reader(func(context.Context, string) (string, bool, error) {
		t.Fatal("invoked upstream before validation")
		return "", false, nil
	})
	for _, s := range []*Secrets{nil, New("stg", "staging", unavailable), New("prod", "staging", nil), New("dev", "", unavailable)} {
		if _, err := s.Staging(ctx); err == nil {
			t.Fatal("unavailable configuration accepted")
		}
	}
}

type badMatcher struct{}

func (badMatcher) Error() string { panic("private error text") }
func (badMatcher) Is(error) bool { panic("external matcher") }
func (badMatcher) As(any) bool   { panic("external matcher") }

func TestSDKFailuresPreserveOnlyCancellationAndSafeOwnerText(t *testing.T) {
	for _, cause := range []error{badMatcher{}, context.Canceled, context.DeadlineExceeded} {
		s := New("prod", "test-name", reader(func(context.Context, string) (string, bool, error) {
			return "private-value", true, cause
		}))
		values, err := s.Staging(t.Context())
		if values != nil || err == nil || err.Error() != string(fetchFailed) || Message(err) != string(fetchFailed) {
			t.Fatal("failure did not preserve safe staging envelope")
		}
		for _, stop := range []error{context.Canceled, context.DeadlineExceeded} {
			if errors.Is(err, stop) != (cause == stop) {
				t.Fatal("unexpected cancellation cause")
			}
		}
	}
}

type absentClient struct{}

func (*absentClient) Configured() bool { panic("called a typed-nil client") }
func (*absentClient) GetString(context.Context, string) (string, bool, error) {
	panic("read from a typed-nil client")
}

func TestTypedNilReaderUsesOwnerAvailabilityFailure(t *testing.T) {
	s := New("dev", "staging", (*absentClient)(nil))
	if s.Availability() != unavailable {
		t.Fatal("typed-nil dependency advertised availability")
	}
	if values, err := s.Staging(t.Context()); values != nil || Message(err) != string(unavailable) {
		t.Fatal("unexpected missing reader envelope")
	}
}

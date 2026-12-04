package read

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

type reader func(context.Context, string) (string, bool, error)

func (reader) Configured() bool { return true }
func (f reader) ReadResource(c context.Context, key secrets.Resource) (secrets.Text, error) {
	value, present, err := f(c, string(key))
	if !present {
		return secrets.Text{State: secrets.Absent}, err
	}
	return secrets.Text{State: secrets.Present, Value: value}, err
}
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
			s := New("prod", reader(func(got context.Context, name string) (string, bool, error) {
				calls++
				if got != ctx || name != "console.staging-backend" {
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
	for _, s := range []*Secrets{nil, New("", unavailable), New("stg", unavailable), New("prod", nil), New("dev", unboundReader{})} {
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
		s := New("prod", reader(func(context.Context, string) (string, bool, error) {
			return "private-value", true, cause
		}))
		values, err := s.Staging(t.Context())
		if values != nil || err == nil || err.Error() != FetchFailed.Error() {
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
func (*absentClient) ReadResource(context.Context, secrets.Resource) (secrets.Text, error) {
	panic("read from a typed-nil client")
}

func TestTypedNilReaderUsesOwnerAvailabilityFailure(t *testing.T) {
	s := New("dev", (*absentClient)(nil))
	if s.Availability() != Unavailable {
		t.Fatal("typed-nil dependency advertised availability")
	}
	if values, err := s.Staging(t.Context()); values != nil || err != Unavailable {
		t.Fatal("unexpected missing reader envelope")
	}
}

type unboundReader struct{}

func (unboundReader) Configured() bool { return true }
func (unboundReader) ReadResource(context.Context, secrets.Resource) (secrets.Text, error) {
	return secrets.Text{State: secrets.Unbound}, nil
}

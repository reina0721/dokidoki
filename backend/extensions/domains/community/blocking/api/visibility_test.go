package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
)

type identityFailure struct{ err error }

func (i identityFailure) ValidSession(context.Context, struct {
	UUID string
	UID  *int64
}, string) (bool, error) {
	return false, i.err
}
func (i identityFailure) HintUUID(context.Context, int64, string) (string, error) { return "", i.err }

func TestVisibilityReturnsViewerQueryErrorsAndAnonymousFacts(t *testing.T) {
	ctx := t.Context()
	failure := errors.New("viewer lookup unavailable")
	v, err := blocking.BindContentPolicy(blocking.VisibilityInputs{Accounts: identityFailure{failure}})
	if err != nil {
		t.Fatal(err)
	}
	facts, err := v.ForSession(ctx, "", "")
	if err != nil || facts.Viewer != "" || len(facts.Authors)+len(facts.Tags)+len(facts.Keywords)+len(facts.Expressions) != 0 {
		t.Fatalf("anonymous facts %v, %v", facts, err)
	}
	facts, err = v.ForSession(ctx, "known", "token")
	if !errors.Is(err, failure) || facts.Viewer != "" {
		t.Fatalf("comment identity failure %v, %v", facts, err)
	}
	facts, err = v.ForHint(ctx, 42, "hint")
	if !errors.Is(err, failure) || facts.Viewer != "" {
		t.Fatalf("hint identity failure %v, %v", facts, err)
	}
}

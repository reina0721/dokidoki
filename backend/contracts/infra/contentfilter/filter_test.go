package contentfilter_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
)

func TestSeverityOrderAndNilCheck(t *testing.T) {
	if !(contentfilter.ActionAllow.Severity() < contentfilter.ActionMask.Severity() &&
		contentfilter.ActionMask.Severity() < contentfilter.ActionPostThenReview.Severity() &&
		contentfilter.ActionPostThenReview.Severity() < contentfilter.ActionSilentQueue.Severity() &&
		contentfilter.ActionSilentQueue.Severity() < contentfilter.ActionReject.Severity()) {
		t.Fatal("unexpected action severity ordering")
	}
	d := contentfilter.Check(context.Background(), nil, "hello")
	if d.Action != contentfilter.ActionAllow || d.Sanitized != "hello" {
		t.Fatalf("nil checker decision: %+v", d)
	}
}

package api_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
)

func TestZeroUIDIsPresent(t *testing.T) {
	var absent api.Subject
	var zero int64
	withZero := api.Subject{UID: &zero}
	if absent.UID != nil || withZero.UID == nil || *withZero.UID != 0 {
		t.Fatal("lost the distinction between absent and zero UID")
	}
}

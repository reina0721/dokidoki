package compat_test

import (
	"net/http"
	"testing"
)

func verifyOperation(t *testing.T, get func(string, string) (int, http.Header, string)) {
	t.Helper()
	if status, _, body := get("/test-extension?source=fixture", ""); status != http.StatusAccepted || body != "" {
		t.Fatalf("external route contribution did not preserve operation, transaction and deadline: %d %q", status, body)
	}
}

package fixtures

import (
	"net/http"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
)

func LogControlTLS(t testing.TB, settings map[string]string) (authenticated, anonymous *http.Client, operatorDER []byte) {
	return siteprocess.LogControlTLS(t, settings)
}

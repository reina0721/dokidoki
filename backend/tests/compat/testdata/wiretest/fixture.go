// Package wiretest supplies the real HTTP codec to focused endpoint tests.
package wiretest

import (
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"
	"testing"
)

func JSON(t *testing.T) api.JSON {
	t.Helper()
	return api.JSON{}
}

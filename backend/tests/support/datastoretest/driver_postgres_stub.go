//go:build !postgres

package datastoretest

import "testing"

func isolatePostgresTestURI(_ testing.TB, uri string) string {
	return uri
}

// Package wirecheck compares the HTTP response from a running release to its frozen wire contract.
package wirecheck

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type Response struct {
	Status int
	Header http.Header
	Body   string
}

func Stable(t *testing.T, status int, header http.Header, body string) Response {
	t.Helper()
	date := header.Values("Date")
	if len(date) != 1 {
		t.Fatalf("Date header count %d", len(date))
	}
	if _, err := http.ParseTime(date[0]); err != nil {
		t.Fatalf("invalid Date header %q", date)
	}
	header.Del("Date")
	return Response{status, header, body}
}

func Read(t *testing.T, file string) map[string]Response {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]Response
	if err = json.Unmarshal(b, &expected); err != nil {
		t.Fatal(err)
	}
	return expected
}

func Anonymous(t *testing.T, client *http.Client, base string, want map[string]Response) {
	t.Helper()
	if len(want) != 111 {
		t.Fatalf("anonymous HTTP oracle has %d routes", len(want))
	}
	for _, route := range slices.Sorted(maps.Keys(want)) {
		t.Run(route, func(t *testing.T) {
			method, path, _ := strings.Cut(route, " ")
			request, err := http.NewRequestWithContext(t.Context(), method, base+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			got := Stable(t, response.StatusCode, response.Header, string(body))
			if !reflect.DeepEqual(got, want[route]) {
				t.Errorf("wire mismatch\n got %#v\nwant %#v", got, want[route])
			}
		})
	}
}

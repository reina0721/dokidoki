package videoupload_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload"
)

type section struct {
	keys   []string
	values map[string]string
}

func (s *section) Lookup(key string) (string, bool) {
	s.keys = append(s.keys, key)
	value, ok := s.values[key]
	return value, ok
}
func TestSettingsRemainScopedAndUntrimmed(t *testing.T) {
	keys := []string{"CF_STREAM_TUS_ENDPOINT_URL", "CF_STREAM_TOKEN", "VIDEO_UPLOAD_DEPENDENCY_POLICY", "DEPENDENCY_CFSTREAM_POLICY"}
	for _, v := range []map[string]string{nil, {keys[0]: "https://stream.test"}, {keys[1]: " "}, {keys[0]: "  endpoint ", keys[1]: "  token "}} {
		s := &section{values: v}
		cfg, err := videoupload.Load(t.Context(), s)
		if err != nil || !slices.Equal(s.keys, []string{"VIDEO_UPLOAD_ENDPOINT", keys[0], "VIDEO_UPLOAD_BEARER_TOKEN", keys[1], keys[2], keys[3]}) || cfg.Endpoint != v[keys[0]] || cfg.Token != v[keys[1]] {
			t.Fatalf("settings or lookups changed: %v, keys %v", err, s.keys)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := videoupload.Load(ctx, &section{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRegistrationLeavesBorrowedClientUnmodified(t *testing.T) {
	borrowed := &http.Client{}
	if _, err := videoupload.Bind(videoupload.Inputs{Settings: videoupload.Settings{}, Client: borrowed}); err != nil {
		t.Fatal(err)
	}
	if borrowed.Transport != nil || borrowed.Timeout != 0 || borrowed.Jar != nil || borrowed.CheckRedirect != nil {
		t.Fatal("registration modified caller's client")
	}
}

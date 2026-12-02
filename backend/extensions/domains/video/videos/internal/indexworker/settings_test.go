package indexworker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type section map[string]string

func (s section) Lookup(key string) (string, bool) { v, ok := s[key]; return v, ok }

func TestSettingsBoundLeaseAndReadOnlyAction(t *testing.T) {
	ctx := context.Background()
	s, err := Load(ctx, section{})
	if err != nil || s.validate(30*time.Second) != nil {
		t.Fatal(s, err)
	}
	var bad *config.FieldError
	if err := s.validate(s.AttemptTimeout); !errors.As(err, &bad) || bad.Field != timeoutKey {
		t.Fatal(err)
	}
	for _, key := range []string{pollKey, timeoutKey, inventoryKey} {
		_, err = Load(ctx, section{key: "private-sentinel"})
		if !errors.As(err, &bad) || bad.Field != key || strings.Contains(err.Error(), "sentinel") {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		action, id string
		ok         bool
	}{
		{"", "", true}, {"status", "", true}, {"manual", "", true}, {"manual", "7", true}, {"manual", "0", false}, {"replay", "7", true},
		{"replay", "", false}, {"inventory", "5", false}, {"status", "42", false}, {"manual", "9007199254740992", false}, {"invalid-secret", "", false},
	} {
		_, err := LoadOps(ctx, section{actionKey: c.action, idKey: c.id})
		if (err == nil) != c.ok || err != nil && strings.Contains(err.Error(), "secret") {
			t.Fatal(c, err)
		}
	}
}

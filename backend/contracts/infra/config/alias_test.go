package config_test

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type aliases map[string]string

func (s aliases) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestAliasPreservesPresenceAndDiagnosticSpelling(t *testing.T) {
	const canonical, old = "UPLOAD_TOKEN", "OLD_TOKEN"
	for _, tc := range []struct {
		s            aliases
		value, field string
		conflict     bool
	}{
		{nil, "", canonical, false}, {aliases{old: ""}, "", old, false}, {aliases{canonical: ""}, "", canonical, false},
		{aliases{old: " spaced "}, " spaced ", old, false}, {aliases{canonical: "same", old: "same"}, "same", canonical, false},
		{aliases{canonical: "private", old: ""}, "", canonical, true}, {aliases{canonical: "", old: "private"}, "", canonical, true},
	} {
		v, f, e := config.Alias(tc.s, canonical, old)
		if v != tc.value || f != tc.field || (e != nil) != tc.conflict {
			t.Fatal("incorrect alias result", f, e)
		}
		if e != nil {
			var field *config.FieldError
			if !errors.As(e, &field) || field.Field != canonical || e.Error() != "invalid configuration field "+canonical {
				t.Fatal("unsafe configuration diagnostic", e)
			}
		}
	}
}

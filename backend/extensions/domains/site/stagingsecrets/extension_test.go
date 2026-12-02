package stagingsecrets

import "testing"

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestDeploymentConfiguration(t *testing.T) {
	for _, tc := range []struct {
		s          section
		mode, name string
	}{{nil, "dev", ""}, {section{"SERVER_ENV": "stg", "AWS_SECRET_NAME": "stage"}, "stg", "stage"}, {section{"SERVER_ENV": ""}, "", ""}} {
		cfg, err := Load(t.Context(), tc.s)
		if err != nil || cfg.Environment != tc.mode || cfg.Name != tc.name {
			t.Fatal(cfg, err)
		}
	}
}

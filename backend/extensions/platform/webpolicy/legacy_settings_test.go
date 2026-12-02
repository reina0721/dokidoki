package webpolicy

import "testing"

type policySection map[string]string

func (s policySection) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestHistoricalOriginInputs(t *testing.T) {
	c, err := Load(t.Context(), policySection{"SERVER_ROOT_URL": ".Example.test"})
	if err != nil || c.RootDomain != "example.test" {
		t.Fatal(c, err)
	}
	if _, err := Load(t.Context(), policySection{"CORS_ALLOWED_ORIGINS": "*"}); err == nil {
		t.Fatal("wildcard accepted with credentials")
	}
}

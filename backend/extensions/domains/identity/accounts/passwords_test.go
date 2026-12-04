package accounts

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type passwordSection map[string]string

func (s passwordSection) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestPasswordPolicyConfiguration(t *testing.T) {
	for _, v := range []passwordSection{nil, {"ACCOUNTS_BCRYPT_COST": "", "ACCOUNTS_BCRYPT_MAX_IN_FLIGHT": "0"}} {
		cfg, err := LoadPasswords(t.Context(), v)
		if err != nil || cfg.Cost != 8 || cfg.MaxInFlight != 0 {
			t.Fatal("defaults changed")
		}
	}
	cfg, err := LoadPasswords(t.Context(), passwordSection{"ACCOUNTS_BCRYPT_COST": "9", "ACCOUNTS_BCRYPT_MAX_IN_FLIGHT": "2"})
	if err != nil || cfg.Cost != 9 || cfg.MaxInFlight != 2 {
		t.Fatal("explicit policy missed")
	}
	for k, values := range map[string][]string{"ACCOUNTS_BCRYPT_COST": {"private", "0", "3", "32"}, "ACCOUNTS_BCRYPT_MAX_IN_FLIGHT": {"private", "-1", "9999999999999999999999999999"}} {
		for _, v := range values {
			_, err := LoadPasswords(t.Context(), passwordSection{k: v})
			var f *config.FieldError
			if !errors.As(err, &f) || f.Field != k {
				t.Fatal("missing field-local error")
			}
		}
	}
	if _, err := BindPasswords(PasswordInputs{Settings: PasswordSettings{Cost: 32}}); err == nil {
		t.Fatal("direct embedding accepted invalid cost")
	}
}

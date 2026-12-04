package issue

import "testing"

func TestIssueRejectsMalformedIdentityBeforeQuota(t *testing.T) {
	s := Accounts{}
	for _, tc := range []struct {
		uid   int64
		token string
	}{{3, ""}, {-1, "issued"}, {1 << 53, "issued"}} {
		r := s.CreateInvitation(t.Context(), tc.uid, tc.token)
		if r.State != InvalidIssuer {
			t.Fatal(r)
		}
	}
}

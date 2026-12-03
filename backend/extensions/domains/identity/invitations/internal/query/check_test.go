package query

import "testing"

func TestMalformedCodeCannotReachMongoOrRevealUser(t *testing.T) {
	s := Accounts{}
	for _, code := range []string{"", "KIRA-lower-A001", "KIRA-A001-B002 "} {
		checked, err := s.CheckInvitation(t.Context(), code)
		if checked != InvalidCode || err != nil {
			t.Fatal(checked)
		}
		found := s.InvitationUser(t.Context(), code)
		if found.State != InvalidInvitation || found.UUID != "" || found.UID != 0 {
			t.Fatal(found)
		}
	}
}

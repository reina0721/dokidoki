package ledger

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"golang.org/x/sys/windows"
)

func TestBroadWindowsACLRejectedOnDirectoryAndExistingFile(t *testing.T) {
	dir := testcheckout.PrivateDir(t)
	path := filepath.Join(dir, "journal.db")
	cfg := Settings{Journal: path, Capacity: 2}
	allowEveryone := func(path string) {
		t.Helper()
		user, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			t.Fatal(err)
		}
		sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;FR;;;WD)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
		if err != nil {
			t.Fatal(err)
		}
		acl, _, err := sd.DACL()
		if err != nil || windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil) != nil {
			t.Fatal("cannot set fixture's broad ACL")
		}
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	allowEveryone(path)
	if j, err := openJournal(cfg, fixtureID("fixture")); err == nil {
		j.db.Close()
		t.Fatal("existing file allows external readers")
	}
	// Broaden only an empty synthetic sibling; other fixture data remains private.
	other := testcheckout.PrivateDir(t)
	allowEveryone(other)
	cfg.Journal = filepath.Join(other, "journal.db")
	if j, err := openJournal(cfg, fixtureID("fixture")); err == nil {
		j.db.Close()
		t.Fatal("directory allows external readers")
	}
}

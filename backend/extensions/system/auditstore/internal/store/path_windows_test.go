package store

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func privateDir(t testing.TB) string {
	t.Helper()
	path := t.TempDir()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal("cannot identify test owner")
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal("invalid test access descriptor")
	}
	acl, _, err := sd.DACL()
	if err != nil || windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil) != nil {
		t.Fatal("could not isolate fixture directory")
	}
	return path
}

func TestBroadWindowsACLRejectedOnDirectoryAndExistingFile(t *testing.T) {
	dir := privateDir(t)
	path := filepath.Join(dir, "journal.db")
	cfg := Settings{Destination: "isolated", Journal: path, Capacity: 2, Days: 30}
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
	if j, err := openJournal(cfg); err == nil {
		j.db.Close()
		t.Fatal("existing file allows external readers")
	}
	// Broaden only an empty synthetic sibling; other fixture data remains private.
	other := privateDir(t)
	allowEveryone(other)
	cfg.Journal = filepath.Join(other, "journal.db")
	if j, err := openJournal(cfg); err == nil {
		j.db.Close()
		t.Fatal("directory allows external readers")
	}
}

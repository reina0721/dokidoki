package crypto

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestMasterKeyProtectedDACL(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadOrGenerateMasterKey(dir); err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	want, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	got, err := windows.GetNamedSecurityInfo(filepath.Join(dir, "master.key"), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Fatal("master key DACL must grant access only to the service identity and prevent inheritance")
	}
}

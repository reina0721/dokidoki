package credentials

import (
	"bytes"
	"golang.org/x/crypto/bcrypt"
	"strings"
	"testing"
)

func TestPasswordTruncatesBytesExactlyAtNodeBcryptBoundary(t *testing.T) {
	input := strings.Repeat("x", 71) + "界tail"
	pass := PasswordBytes(input)
	if len(pass) != 72 || !bytes.Equal(pass, []byte(input)[:72]) {
		t.Fatal("bcrypt input lost its byte-level prefix")
	}
	encoded, err := bcrypt.GenerateFromPassword(pass, bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err = bcrypt.CompareHashAndPassword(encoded, PasswordBytes(input+"different tail")); err != nil {
		t.Fatal(err)
	}
	if string(PasswordBytes("sha256hex")) != "sha256hex" || len(UUID()) != 24 || len(Token()) != 64 {
		t.Fatal("credential shape changed")
	}
}

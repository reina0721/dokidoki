package credentials

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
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
	uuid, err := NewID(nil, 24)
	if err != nil {
		t.Fatal(err)
	}
	token, hint, err := NewSession(nil)
	if err != nil || string(PasswordBytes("sha256hex")) != "sha256hex" || len(uuid) != 24 || len(token) != 64 || len(hint) != 64 || token == hint {
		t.Fatal("credential shape changed")
	}
}

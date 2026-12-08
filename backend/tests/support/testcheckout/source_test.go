package testcheckout_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestCopyAndWalkExcludePrivateInputs(t *testing.T) {
	root, copyDir := t.TempDir(), t.TempDir()
	private := rand.Text()
	for name, data := range map[string]string{
		"extension.go":            "package fixture",
		".env":                    private,
		"secrets/" + private + ".json": private,
	} {
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := testcheckout.Copy(copyDir, root); err != nil {
		t.Fatal(err)
	}
	hashTree := func(base string) map[string]string {
		t.Helper()
		sums := map[string]string{}
		if err := testcheckout.Walk(base, func(name string, d fs.DirEntry) error {
			if d.IsDir() {
				return nil
			}
			b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(name)))
			if err != nil {
				return err
			}
			s := sha256.Sum256(b)
			sums[name] = hex.EncodeToString(s[:])
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return sums
	}
	input := hashTree(root)
	staged := hashTree(copyDir)
	if len(input) != 1 || input["extension.go"] == "" || !reflect.DeepEqual(input, staged) {
		t.Fatalf("private input leaked or staged source omitted: input=%v staged=%v", input, staged)
	}
	encoded, err := json.Marshal(struct {
		Input, Staged map[string]string
	}{input, staged})
	if err != nil || bytes.Contains(encoded, []byte(private)) {
		t.Fatalf("evidence included private marker or failed marshal: %v", err)
	}
}

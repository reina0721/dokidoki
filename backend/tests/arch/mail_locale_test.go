package arch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestGeneratedMailLocalePolicy(t *testing.T) {
	f := platformCheckout(t, "mail-locale-policy")
	fixtures := filepath.Join(f.root, "tests/arch/testdata")
	if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/integrations/mailreceipt"), filepath.Join(fixtures, "expression/extensions/integrations/mailreceipt")); err != nil {
		t.Fatal(err)
	}
	consumer := filepath.Join(f.dir, "tests/maillocale")
	if err := testcheckout.Copy(consumer, filepath.Join(fixtures, "maillocale")); err != nil {
		t.Fatal(err)
	}
	golden, err := testcheckout.ReadFile(filepath.Join(f.root, "extensions/domains/identity/verification/internal/mailcopy/testdata/verification-mail.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(consumer, "verification-mail.golden.json"), golden)
	path := filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var site spi.Profile
	if err := json.Unmarshal(raw, &site); err != nil {
		t.Fatal(err)
	}
	index := slices.Index(site.Selected, "integrations.maildelivery.delivery")
	if index < 0 {
		t.Fatal("full profile has no SMTP adapter to substitute")
	}
	site.Selected[index] = "integrations.mailreceipt.delivery"
	raw, err = json.MarshalIndent(site, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, path, append(raw, '\n'))
	f.remove("extensions/integrations/maildelivery")
	f.startCold()
	regenerateRemovalProfile(f, "serverfull")
	f.catalog("check", "serverfull", 0)
	f.platformDependencies("server", "extensions/integrations/maildelivery")
	out := f.databaseTest("mail language isolation and expiry version rollback", "maillocale")
	if !bytes.Contains(out, []byte("--- PASS: TestMailLocaleAcrossInstancesAndVersionRollback ")) {
		t.Fatal("generated HTTP mail fixture did not run")
	}
}

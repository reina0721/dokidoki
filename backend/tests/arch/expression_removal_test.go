package arch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestVerificationTemplatesRemainUsableAndRemovable(t *testing.T) {
	f := platformCheckout(t, "expression-owner-removal")
	fixture := filepath.Join(f.root, "tests/arch/testdata/expression")
	if err := testcheckout.Copy(f.dir, fixture); err != nil {
		t.Fatal(err)
	}

	const platformLeaf = "extensions/platform/expression"
	profilePath := filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json")
	var site spi.Profile
	profile, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(profile, &site); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"platform.expression.renderer", "domains.verification.resources", "domains.verification.templates", "domains.verification.mail", "integrations.maildelivery.delivery"} {
		if !slices.Contains(site.Selected, id) {
			t.Fatal("missing release prerequisite", id)
		}
	}
	site.Selected[slices.Index(site.Selected, "integrations.maildelivery.delivery")] = "integrations.mailreceipt.delivery"
	const verificationLeaf = "extensions/domains/identity/verification"
	verifyMail := func(step string) {
		t.Helper()
		data, err := json.MarshalIndent(site, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, profilePath, append(data, '\n'))
		regenerateRemovalProfile(f, "serverfull")
		f.catalog("check", "serverfull", 0)
		output := f.databaseTest(step, "expressionlegacy")
		if !bytes.Contains(output, []byte("--- PASS: TestFrozenDeliveryThroughRegisterMail ")) {
			t.Fatal("mail delivery fixture did not execute")
		}
	}
	verifyMail("deliver frozen mail through full shared renderer")

	// Simulate a pre-resource-slot release, including physical absence of the
	// optional renderer leaf. Keep the existing template and sender slots.
	f.remove(platformLeaf)
	withoutRenderer := func(id string) bool {
		return id == "platform.expression.renderer" || id == "domains.verification.resources"
	}
	site.Selected = slices.DeleteFunc(site.Selected, withoutRenderer)
	// The HTTP fixture links both release catalogs, even when starting serverfull.
	litePath := filepath.Join(f.dir, "extensions/catalog/serverlite/profile.json")
	liteData, err := os.ReadFile(litePath)
	if err != nil {
		t.Fatal(err)
	}
	var lite spi.Profile
	if err = json.Unmarshal(liteData, &lite); err != nil {
		t.Fatal(err)
	}
	lite.Selected = slices.DeleteFunc(lite.Selected, withoutRenderer)
	liteData, err = json.MarshalIndent(lite, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, litePath, append(liteData, '\n'))
	regenerateRemovalProfile(f, "serverlite")
	f.catalog("check", "serverlite", 0)
	verifyMail("deliver frozen mail through local renderer")

	// Switch to a separately generated product with its own embedded resources,
	// removing both the mail owner and the independent expected-output file.
	f.remove(verificationLeaf)
	f.remove("tests/expressionlegacy")
	if err := testcheckout.Copy(filepath.Join(f.dir, platformLeaf), filepath.Join(f.root, platformLeaf)); err != nil {
		t.Fatal(err)
	}
	writeRemovalProfile(f, "bulletin", []string{"platform.expression.renderer", "domains.bulletin.resources", "domains.bulletin.display"})
	f.catalog("generate", "bulletin", 0)
	f.catalog("check", "bulletin", 0)
	f.startCold()
	exe := f.binary("bulletin")
	var texts []string
	if err := json.Unmarshal(f.command("render independent text and HTML", exe, nil, 0), &texts); err != nil {
		t.Fatal(err)
	}
	for i := range texts {
		texts[i] = strings.TrimRight(texts[i], "\r\n")
	}
	if !slices.Equal(texts, []string{"Bulletin: <01>", "<aside>Bulletin: &lt;01&gt;</aside>"}) {
		t.Fatal("independent text/HTML output or escaping changed")
	}
	files := f.command("inspect independent product embed files", "go", []string{"list", "-mod=readonly", "-deps", "-f", "{{.ImportPath}} {{join .EmbedFiles \" \"}}", "./cmd/bulletin"}, 0)
	if !bytes.Contains(files, []byte(product+"/extensions/domains/site/bulletin bulletin.html bulletin.txt")) ||
		bytes.Contains(files, []byte(product+"/"+verificationLeaf)) || bytes.Contains(files, []byte("verification.html")) {
		t.Fatal("independent product has incorrect linked packages or embed files")
	}
	binary, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"Enter this code to finish creating your DokiDoki account.", "<p>{{.Instruction}}</p>"} {
		if bytes.Contains(binary, []byte(marker)) {
			t.Fatal("compiled product retained a removed owner's resources")
		}
	}
	writeMatrixEvidence(t, f.data.Case, f.data.Commands)
}

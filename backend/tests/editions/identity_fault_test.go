package editions_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

// Only registration's transaction acknowledgement is decorated. The real host
// still owns the transaction, prepared schemas, receipt ledger and audit sink.
func registrationFault(t *testing.T, dir, edition string) {
	t.Helper()
	if err := testcheckout.Copy(filepath.Join(dir, "extensions", "system", "identityfault"), filepath.Join("testdata", "identity-fault")); err != nil {
		t.Fatal(err)
	}
	edit := func(path string, change func(map[string]any)) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var obj map[string]any
		if err = json.Unmarshal(raw, &obj); err != nil {
			t.Fatal(err)
		}
		change(obj)
		raw, err = json.MarshalIndent(obj, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	edit(filepath.Join(dir, "extensions", "domains", "identity", "accounts", "extension.json"), func(m map[string]any) {
		changed := 0
		for _, u := range m["units"].([]any) {
			unit := u.(map[string]any)
			if unit["id"] != "domains.accounts.registration" {
				continue
			}
			for _, raw := range unit["requires"].([]any) {
				edge := raw.(map[string]any)
				if edge["name"] == "transaction.within" && edge["to"] == "in.Transactions" {
					edge["name"] = "identityfault.registration-ack"
					changed++
				}
			}
		}
		if changed != 1 {
			t.Fatal("registration no longer selects its acknowledgement source")
		}
	})
	edit(filepath.Join(dir, "extensions", "catalog", "serverfull", "profile.json"), func(m map[string]any) {
		units := append(m["selected"].([]any), "system.identityfault.registration", "platform.audit.recorder", "system.auditstore.sink", "system.auditstore.adapter."+edition+".destination")
		if edition == "sqlite" {
			units = append(units, "system.auditstore.adapter.sqlite.schema")
		}
		m["selected"] = units
	})
}

func TestIdentityRegistrationCommitAcknowledgement(t *testing.T) {
	for _, edition := range []string{"sqlite", "mongo"} {
		t.Run(edition, func(t *testing.T) {
			binary := buildEditionCommand(t, edition, "server", "serverfull", filepath.Join("testdata", edition, "identity-server.json"), []string{"extensions/system/identityfault", "extensions/system/auditstore/adapters/" + edition},
				func(t *testing.T, dir string) { registrationFault(t, dir, edition) })
			db := identityStorage(t, edition)
			peer := verificationPeer(t)
			env := slices.Concat(db.Writer, db.Audit, peer.settings, []string{"CORS_ALLOWED_ORIGINS=https://identity.example", "ADMISSION_ALLOWED_ORIGINS=https://identity.example", "ADMISSION_ENFORCE_ORIGIN=guarded",
				"AUDIT_JOURNAL_PATH=" + filepath.Join(testcheckout.PrivateDir(t), "facts.db"), "AUDIT_RETENTION_DAYS=30", "AUDIT_DESTINATION_ID=identity-commit"})
			client, url, stop := siteprocess.StartWithReadiness(t, binary, t.TempDir(), env, http.StatusOK)
			site := identitySite{client, url}
			const email = "commit@example.test"
			const invite = "KIRA-AAAA-BBBB"
			db.do("invite", "", invite)
			code, _ := site.challenge(t, db, peer, email, "accept")
			response := site.call(t, false, "POST", "/user/registering", registrationBody(email, "commitUser", code, invite), "")
			if len(response.cookies) != 0 || response.Token != "" {
				t.Fatal("unknown commit returned authenticated session credentials")
			}
			state := db.state(email, invite)
			if state.UUID == "" || state.UID != 1 || state.Accounts != 1 || state.Profiles != 1 || state.Settings != 1 || state.ClaimUUID != state.UUID || state.ClaimUID != 1 || state.Counter != 1 || !state.Used || len(state.Receipts) != 1 || state.Receipts[0].Outcome != "accepted" {
				t.Fatal("committed registration not independently recoverable after lost acknowledgement")
			}
			stop()
			var facts []identityFact
			deadline := time.Now().Add(3 * time.Second)
			for {
				facts = db.invoke(identityAction{Action: "audit"}).Facts
				if len(facts) > 0 || time.Now().After(deadline) {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if len(facts) != 1 || facts[0].Outcome != "unconfirmed" || facts[0].Object != audit.Ref("account", state.UUID).String() {
				t.Fatal("registration commit did not yield a single unconfirmed audit for the persisted account")
			}
			select {
			case <-peer.received:
				t.Fatal("lost commit triggered mail redelivery")
			default:
			}
		})
	}
}

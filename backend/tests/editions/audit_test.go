package editions_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	bolt "go.etcd.io/bbolt"
)

// Read the journal only after the owning server has drained and released the
// file. Keys and facts are checked independently of the submit/replay code.
func pendingAudit(t *testing.T, path string) map[string]audit.Fact {
	t.Helper()
	file, err := bolt.Open(path, 0600, &bolt.Options{ReadOnly: true, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pending := map[string]audit.Fact{}
	err = file.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte("pending"))
		if b == nil {
			t.Fatal("missing pending bucket")
		}
		return b.ForEach(func(k, v []byte) error {
			var f audit.Fact
			if err := json.Unmarshal(v, &f); err != nil {
				return err
			}
			if !f.Valid() || f.ID != string(k) {
				t.Fatal("invalid journaled fact")
			}
			pending[f.ID] = f
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	return pending
}

func TestAuditedControlServerEditions(t *testing.T) {
	for _, edition := range []string{"sqlite", "mongo"} {
		t.Run(edition, func(t *testing.T) {
			bin := buildEditionCommand(t, edition, "server", "serverfull", filepath.Join("testdata", edition, "audit-server.json"), []string{"extensions/platform/audit", "extensions/system/auditstore", "extensions/system/auditstore/adapters/" + edition})
			db := operationsDatabase(t, edition)
			journal := filepath.Join(testcheckout.PrivateDir(t), "audit.db")
			policy := map[string]string{}
			operator, anonymous, der := siteprocess.LogControlTLS(t, policy)
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := listener.Addr().String()
			if err := listener.Close(); err != nil {
				t.Fatal(err)
			}
			policy["LOG_CONTROL_LISTEN"] = addr
			policy["AUDIT_JOURNAL_PATH"] = journal
			policy["AUDIT_JOURNAL_CAPACITY"] = "32"
			policy["AUDIT_RETENTION_DAYS"] = "30"
			env := slices.Concat(db.Writer, db.Audit)
			for k, v := range policy {
				env = append(env, k+"="+v)
			}
			start := func() (string, func()) {
				_, url, stop := siteprocess.StartWithReadiness(t, bin, t.TempDir(), append(slices.Clone(env), "AUDIT_DESTINATION_ID=edition-audit"), http.StatusOK)
				return url, stop
			}
			_, stop := start()
			private := "https://" + addr + "/level/reset"
			request := func(client *http.Client) (*http.Response, error) {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, private, nil)
				if err != nil {
					return nil, err
				}
				return client.Do(req)
			}
			if r, err := request(anonymous); err == nil {
				r.Body.Close()
				t.Fatal("private control accepted an anonymous client")
			}
			db.observe(t, "block-facts")
			r, err := request(operator)
			if err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
			if r.StatusCode != http.StatusNoContent || r.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("durably queued private operation returned %d", r.StatusCode)
			}
			if len(db.observe(t, "facts").Facts) != 0 {
				t.Fatal("sink inserted through the failure fixture")
			}
			stop()
			queued := pendingAudit(t, journal)
			beforeReplay, err := os.ReadFile(journal)
			if err != nil {
				t.Fatal(err)
			}
			actor := audit.Ref("operator", string(der)).String()
			var outcomes []string
			var correlation string
			for _, f := range queued {
				if f.Action != "telemetry.level.reset" || f.Actor != actor || f.Object != "" || (correlation != "" && f.CorrelationID != correlation) {
					t.Fatal("journaled control decision changed identity")
				}
				correlation = f.CorrelationID
				outcomes = append(outcomes, f.Outcome)
			}
			slices.Sort(outcomes)
			if !slices.Equal(outcomes, []string{"allowed", "succeeded"}) {
				t.Fatal("missing control decisions in journal", outcomes)
			}
			// Start the same release with the same physical destination and journal
			// but a different logical identity. It must reject the pending work.
			ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
			cert, key, _ := siteprocess.Certificate(t)
			publicListener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port := publicListener.Addr().(*net.TCPAddr).Port
			if err := publicListener.Close(); err != nil {
				t.Fatal(err)
			}
			wrong := exec.CommandContext(ctx, bin)
			wrong.Dir = t.TempDir()
			wrong.Env = append(testcheckout.RuntimeEnv(), env...)
			wrong.Env = append(wrong.Env, "AUDIT_DESTINATION_ID=other-edition", "SERVER_ENV=dev", "SERVER_HOST=127.0.0.1", "SERVER_TLS_MODE=direct", "SERVER_PORT="+strconv.Itoa(port), "SSL_CERT="+cert, "SSL_KEY="+key, "LOG_LEVEL=error")
			output, err := wrong.CombinedOutput()
			cancel()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatal("mismatched destination did not exit 1")
			}
			validStartFailure := false
			for _, line := range bytes.Split(output, []byte{'\n'}) {
				var failure struct{ Profile, Phase string }
				if json.Unmarshal(line, &failure) == nil && failure.Profile == "serverfull" && failure.Phase == "start" {
					validStartFailure = true
				}
			}
			if !validStartFailure || len(pendingAudit(t, journal)) != 2 {
				t.Fatal("mismatched destination did not preserve the journal")
			}
			db.observe(t, "allow-facts")
			_, stopReplay := start()
			read := func() []storedFact { return db.observe(t, "facts").Facts }
			facts := read()
			due := time.Now().Add(12 * time.Second)
			for len(facts) < 2 && time.Now().Before(due) {
				time.Sleep(40 * time.Millisecond)
				facts = read()
			}
			if len(facts) != 2 {
				t.Fatal("independent reader did not see both replayed decisions")
			}
			db.observe(t, "reader-denied")
			for _, f := range facts {
				event, ok := queued[f.ID]
				if !ok || event.CorrelationID != f.Correlation || event.Action != f.Action || event.Outcome != f.Outcome || event.Actor != f.Actor || event.Object != f.Object || !event.OccurredAt.UTC().Truncate(time.Millisecond).Equal(f.Occurred) || f.Confirmed.Before(f.Occurred) || !f.Expires.Equal(f.Confirmed.AddDate(0, 0, 30)) {
					t.Fatal("confirmed replay differs from the queued event or retention deadline")
				}
			}
			stopReplay()
			if len(pendingAudit(t, journal)) != 0 {
				t.Fatal("confirmed records were left in the journal")
			}
			// Model a lost local acknowledgement: both primary rows already
			// exist, while the recovered journal still has the two original IDs.
			if err := os.WriteFile(journal, beforeReplay, 0600); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(10 * time.Second)
			for len(pendingAudit(t, journal)) > 0 {
				if time.Now().After(deadline) {
					t.Fatal("recovered journal failed to reconcile already-confirmed IDs")
				}
				_, stopAgain := start()
				stopAgain()
			}
			confirmedAgain := read()
			if len(confirmedAgain) != len(facts) {
				t.Fatal("lost acknowledgement changed the number of confirmed events")
			}
			for _, f := range confirmedAgain {
				if !slices.ContainsFunc(facts, func(prior storedFact) bool { return f == prior }) {
					t.Fatal("restart changed immutable content or renewed its retention")
				}
			}

		})
	}
}

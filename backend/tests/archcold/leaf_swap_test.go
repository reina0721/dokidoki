package archcold_test

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestSingleLeafPhysicalSwapAndRemoval(t *testing.T) {
	t.Run("RemoveOptionalDomainLeafOnSQLite", func(t *testing.T) {
		f := productCheckout(t, "single-leaf-removal", false)
		fixtureRoot := filepath.Join(f.root, "tests/archcold/testdata/leafswap")
		if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/domains/site/leafswap"), filepath.Join(fixtureRoot, "probe")); err != nil {
			t.Fatal(err)
		}
		stageSwapHost(t, f, fixtureRoot, "swapshape")

		baseUnits := []string{
			"domains.probes.http",
			"domains.probes.require-writer",
			"integrations.datastore-sqlite.driver",
			"system.config.source",
			"system.datastore.coordinator",
			"system.http.accept",
			"system.storage.readiness",
			"system.storage.router",
			"system.telemetry.logger",
		}
		withLeaf := append(append([]string(nil), baseUnits...), "domains.leafswap.probe")
		writeProfile(f, "swapshape", withLeaf)
		f.catalog("generate", "swapshape", 0)
		f.catalog("check", "swapshape", 0)
		exeWith := f.binary("swapshape")
		f.platformDependencies("swapshape", "go.mongodb.org/mongo-driver", "extensions/integrations/datastore_mongo")
		serveSwapShape(t, f, exeWith, func(client *http.Client, base string) {
			assertStatus(t, client, base+"/healthz", http.StatusOK)
			assertStatus(t, client, base+"/readyz", http.StatusOK)
			assertStatus(t, client, base+"/swap-probe", http.StatusNoContent)
		})

		// Physically delete the optional domain leaf and verify surviving binary compiles & runs cleanly on SQLite.
		f.remove("extensions/domains/site/leafswap")
		f.remove("extensions/catalog/swapshape/catalog_gen.go")
		writeProfile(f, "swapshape", baseUnits)
		f.catalog("generate", "swapshape", 0)
		f.catalog("check", "swapshape", 0)
		exeWithout := f.binary("swapshape")
		f.platformDependencies("swapshape", "extensions/domains/site/leafswap", "go.mongodb.org/mongo-driver", "extensions/integrations/datastore_mongo")
		serveSwapShape(t, f, exeWithout, func(client *http.Client, base string) {
			assertStatus(t, client, base+"/healthz", http.StatusOK)
			assertStatus(t, client, base+"/readyz", http.StatusOK)
			assertStatus(t, client, base+"/swap-probe", http.StatusNotFound)
		})
	})

	t.Run("SwapSecretProviderAndRejectMissingBeforeIO", func(t *testing.T) {
		f := productCheckout(t, "single-provider-swap", false)
		fixtureRoot := filepath.Join(f.root, "tests/archcold/testdata/leafswap")
		if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/integrations/textvault"), filepath.Join(fixtureRoot, "textvault")); err != nil {
			t.Fatal(err)
		}
		if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/domains/site/secretconsumer"), filepath.Join(fixtureRoot, "secretconsumer")); err != nil {
			t.Fatal(err)
		}
		stageSwapHost(t, f, fixtureRoot, "vaultshape")

		// Physically delete native AWS secretreader and substitute textvault.
		f.remove("extensions/integrations/secretreader")
		units := []string{
			"domains.secretconsumer.http",
			"integrations.textvault.serve",
			"system.config.source",
			"system.http.accept",
			"system.telemetry.logger",
		}
		writeProfile(f, "vaultshape", units)
		f.catalog("generate", "vaultshape", 0)
		f.catalog("check", "vaultshape", 0)
		exe := f.binary("vaultshape")
		f.platformDependencies("vaultshape",
			"extensions/integrations/secretreader",
			"github.com/aws/aws-sdk-go-v2/service/secretsmanager",
			"go.mongodb.org/mongo-driver",
		)
		serveSwapShape(t, f, exe, func(client *http.Client, base string) {
			resp, err := client.Get(base + "/secret-check")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "served by external vault") {
				t.Fatalf("unexpected secret-check response: %d %q", resp.StatusCode, body)
			}
		})

		// Removing provider without replacement must fail preflight closed.
		f.remove("extensions/catalog/vaultshape/catalog_gen.go")
		writeProfile(f, "vaultshape", []string{
			"domains.secretconsumer.http",
			"system.config.source",
			"system.http.accept",
			"system.telemetry.logger",
		})
		f.catalog("generate", "vaultshape", 0)
		diag := f.catalog("check", "vaultshape", 1)
		if !strings.Contains(diag, "secrets.read@1") {
			t.Fatalf("missing provider diagnostic lost capability name: %s", diag)
		}
	})
}

func stageSwapHost(t *testing.T, f *archiveFixture, fixtureRoot, shape string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixtureRoot, "host/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	rendered := bytes.ReplaceAll(raw, []byte("catalog/swapshape"), []byte("catalog/"+shape))
	writeFile(t, filepath.Join(f.dir, "cmd", shape, "main.go"), rendered)
}

func serveSwapShape(t *testing.T, f *archiveFixture, exe string, check func(client *http.Client, base string)) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = f.dir
	cmd.Env = append(testcheckout.RuntimeEnv(),
		"DATA_DIR="+t.TempDir(),
		"SERVER_HOST=127.0.0.1",
		"SERVER_PORT="+strconv.Itoa(port),
		"SERVER_ENV=dev",
		"SERVER_TLS_MODE=proxy",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	readyCh := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if strings.TrimSpace(sc.Text()) == "ready" {
				readyCh <- nil
				return
			}
		}
		readyCh <- io.ErrUnexpectedEOF
	}()
	select {
	case err := <-readyCh:
		if err != nil {
			_ = cmd.Process.Kill()
			t.Fatalf("swap shape failed before ready: %v\nstderr:\n%s", err, stderr.String())
		}
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		t.Fatalf("swap shape timed out waiting for ready\nstderr:\n%s", stderr.String())
	}

	client := &http.Client{Transport: &http.Transport{}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	check(client, "http://127.0.0.1:"+strconv.Itoa(port))

	_, _ = io.WriteString(stdin, "stop\n")
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("swap shape did not stop cleanly: %v\nstderr:\n%s", err, stderr.String())
	}
}

func assertStatus(t *testing.T, client *http.Client, url string, want int) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s = %d %q, want %d", url, resp.StatusCode, body, want)
	}
}

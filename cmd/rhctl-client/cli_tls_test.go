package main

// Ticket 29: end-to-end flag handling. These exec the built client binary
// so the real flag.Parse -> parseTLSMode -> checkModeCompatibility ->
// hostctl wiring is exercised, not a copy of it. Build via `go test`'s
// TestMain pattern (go1.26 idiom below).

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

var clientBin = os.Getenv("RHCTL_CLIENT_BIN")

func TestMain(m *testing.M) {
	if clientBin == "" {
		tmp, err := os.CreateTemp("", "rhctl-client-test-*")
		if err != nil {
			panic(err)
		}
		bin := tmp.Name()
		tmp.Close()
		build := exec.Command("go", "build", "-o", bin, ".")
		build.Stderr = os.Stderr
		if err := build.Run(); err != nil {
			panic("build client for tests: " + err.Error())
		}
		clientBin = bin
		defer os.Remove(bin)
	}
	os.Exit(m.Run())
}

func runClient(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(clientBin, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestCLITLSModeFlagsRegistered: the spec'd flags parse (fail-fast only
// happens for genuinely invalid combinations, not unknown-flag errors).
func TestCLITLSModeFlagsRegistered(t *testing.T) {
	// Unknown mode dies with our message, proving the flag was parsed.
	out, err := runClient(t, "-tls-mode", "bogus", "-server", "x:1", "-token", "rh-x")
	if err == nil || !strings.Contains(out, "unknown -tls-mode") {
		t.Fatalf("bad mode not rejected:\n%s", out)
	}

	// webpki + insecure dies with the compatibility message.
	out, err = runClient(t, "-tls-mode", "webpki", "-insecure-skip-verify",
		"-server", "x:1", "-token", "rh-x")
	if err == nil || !strings.Contains(out, "meaningless in webpki mode") {
		t.Fatalf("webpki+insecure not rejected:\n%s", out)
	}

	// webpki with a garbage CA file fails loudly at load time.
	ca := t.TempDir() + "/ca.pem"
	os.WriteFile(ca, []byte("junk"), 0o600) //nolint:errcheck // test fixture
	out, err = runClient(t, "-tls-mode", "webpki", "-tls-ca", ca,
		"-server", "x:1", "-token", "rh-x")
	if err == nil || !strings.Contains(out, "contains no certificates") {
		t.Fatalf("garbage CA not rejected:\n%s", out)
	}
}

// TestCLIDefaultIsTofu: no -tls-mode → tofu semantics (pinfile honored;
// an unloadable pin store blocks startup just as before ticket 29). The
// pinfile path points at a directory — LoadPins must fail on it.
func TestCLIDefaultIsTofu(t *testing.T) {
	bad := t.TempDir() // a directory, not a file
	out, err := runClient(t, "-pinfile", bad, "-server", "127.0.0.1:1", "-token", "rh-x")
	if err == nil || !strings.Contains(out, "loading pin store") {
		t.Fatalf("default mode should fail on unloadable pin store:\n%s", out)
	}
}

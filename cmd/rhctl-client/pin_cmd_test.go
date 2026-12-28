package main

// Ticket 24: pin management CLI. runPinCmd operates directly on the pin
// store (offline file operation; no daemon interaction). Tests cover list,
// forget (success and unknown-address), and the -pinfile/RHCTL_HOME
// resolution via the resolved-pin-path helper.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rhctl/internal/transport"
)

// pinCmdTestEnv gives a test its own pin store path (RHCTL_HOME form).
func pinCmdTestEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("RHCTL_HOME", home)
	return filepath.Join(home, "pins.json")
}

func TestPinCmdList(t *testing.T) {
	path := pinCmdTestEnv(t)
	pins, err := transport.LoadPins(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := pins.Save("srv.example:7781", "abc123"); err != nil {
		t.Fatal(err)
	}
	if err := pins.Save("other.example:7781", "def456"); err != nil {
		t.Fatal(err)
	}

	out, err := runPinCmd([]string{"list"}, path)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, want := range []string{"srv.example:7781", "abc123", "other.example:7781", "def456", path} {
		if !strings.Contains(out, want) {
			t.Errorf("list output missing %q:\n%s", want, out)
		}
	}
}

func TestPinCmdForget(t *testing.T) {
	path := pinCmdTestEnv(t)
	pins, _ := transport.LoadPins(path)
	pins.Save("srv.example:7781", "abc123")
	pins.Save("keep.example:7781", "def456")

	out, err := runPinCmd([]string{"forget", "srv.example:7781"}, path)
	if err != nil {
		t.Fatalf("forget: %v", err)
	}
	if !strings.Contains(out, "srv.example:7781") {
		t.Errorf("forget output should name the address: %s", out)
	}

	// Gone from the store; the other pin survives.
	pins2, err := transport.LoadPins(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pins2.PinFor("srv.example:7781"); ok {
		t.Error("forgotten pin still present")
	}
	if fp, ok := pins2.PinFor("keep.example:7781"); !ok || fp != "def456" {
		t.Errorf("unrelated pin damaged: %q %v", fp, ok)
	}
}

func TestPinCmdForgetUnknown(t *testing.T) {
	path := pinCmdTestEnv(t)
	if _, err := runPinCmd([]string{"forget", "nope.example:7781"}, path); err == nil {
		t.Fatal("forget of unknown address should error")
	}
}

func TestPinCmdUsage(t *testing.T) {
	path := pinCmdTestEnv(t)
	if _, err := runPinCmd([]string{}, path); err == nil {
		t.Error("empty args should print usage and error")
	}
	if _, err := runPinCmd([]string{"bogus"}, path); err == nil {
		t.Error("unknown subcommand should error")
	}
}

// TestPinCmdRespectsRHCTLHome: resolvePinPath honors RHCTL_HOME (the env
// path the systemd unit sets) over the user config default, and an
// explicit -pinfile wins over the env.
func TestPinCmdRespectsRHCTLHome(t *testing.T) {
	home := pinCmdTestEnv(t)
	t.Setenv("RHCTL_HOME", home)
	// Empty pinfile → conventional path under RHCTL_HOME.
	if got := resolvePinPath(""); got != filepath.Join(home, "pins.json") {
		t.Errorf("resolvePinPath(%q) = %q, want under RHCTL_HOME", "", got)
	}
	// Explicit -pinfile wins over the env.
	if got := resolvePinPath("/custom/pins.json"); got != "/custom/pins.json" {
		t.Errorf("explicit pinfile not honored: %q", got)
	}
	// RHCTL_HOME unset → user config default kicks in.
	os.Unsetenv("RHCTL_HOME") //nolint:errcheck // test-local env
	def := resolvePinPath("")
	if strings.Contains(def, home) {
		t.Errorf("default path leaked RHCTL_HOME after unset: %q", def)
	}
}

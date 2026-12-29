package main

// Ticket 29: -tls-mode tofu|webpki. Default "tofu" preserves every current
// behavior; "webpki" switches the client to standard CA verification with
// the pin store inert. Tests cover mode parsing, pool selection, and the
// -insecure-skip-verify compatibility check against the real helpers in
// tls_mode.go.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseTLSMode(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"tofu", "tofu", false},
		{"webpki", "webpki", false},
		{"", "tofu", false}, // empty falls back to the default
		{"bogus", "", true},
		{"TOFU", "", true}, // case-sensitive, matches -mode's strictness
	}
	for _, c := range cases {
		got, err := parseTLSMode(c.in)
		if c.wantErr != (err != nil) {
			t.Errorf("parseTLSMode(%q) err=%v, wantErr=%v", c.in, err, c.wantErr)
		}
		if !c.wantErr && got != c.want {
			t.Errorf("parseTLSMode(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCheckModeCompatibility(t *testing.T) {
	if err := checkModeCompatibility("webpki", true); err == nil {
		t.Fatal("webpki + -insecure-skip-verify must error")
	}
	if err := checkModeCompatibility("webpki", false); err != nil {
		t.Fatalf("webpki alone is compatible: %v", err)
	}
	if err := checkModeCompatibility("tofu", true); err != nil {
		t.Fatalf("tofu + insecure stays legal (bootstrap): %v", err)
	}
}

// TestWebPKIPoolSelection: no CA file → nil pool = system roots; a missing
// or garbage file is a loud error rather than silently trusting nothing.
func TestWebPKIPoolSelection(t *testing.T) {
	pool, err := loadRootPool("")
	if err != nil {
		t.Fatalf("system pool: %v", err)
	}
	if pool != nil {
		t.Fatal("empty -tls-ca should mean system roots (nil pool)")
	}

	missing := filepath.Join(t.TempDir(), "absent.pem")
	if _, err := loadRootPool(missing); err == nil {
		t.Error("absent CA file must error")
	}

	garbage := filepath.Join(t.TempDir(), "garbage.pem")
	if err := os.WriteFile(garbage, []byte("not a certificate\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRootPool(garbage); err == nil {
		t.Error("garbage CA file must error")
	}
}
